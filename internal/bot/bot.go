package bot

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"saivanbot/internal/config"
	"saivanbot/internal/storage"
)

const mediaGroupFlushDelay = 600 * time.Millisecond

type mediaGroupBuffer struct {
	messages []*models.Message
	timer    *time.Timer
}
type pendingSuggestion struct {
	messages []*models.Message
}
type App struct {
	cfg   *config.Config
	store *storage.Store
	tg    *bot.Bot

	mu            sync.Mutex
	replyTargetID int64 // non-zero when admin is replying to a user
	mediaGroups   map[string]*mediaGroupBuffer
	pending       map[int64]*pendingSuggestion
}

func New(cfg *config.Config, store *storage.Store) (*App, error) {
	app := &App{
		cfg:         cfg,
		store:       store,
		mediaGroups: make(map[string]*mediaGroupBuffer),
		pending:     make(map[int64]*pendingSuggestion),
	}

	opts := []bot.Option{
		bot.WithDefaultHandler(app.handleUpdate),
	}

	tg, err := bot.New(cfg.BotToken, opts...)
	if err != nil {
		return nil, fmt.Errorf("init telegram bot: %w", err)
	}
	app.tg = tg

	return app, nil
}
func (a *App) Run(ctx context.Context) {
	log.Println("Bot started")
	a.tg.Start(ctx)
}

func (a *App) handleUpdate(ctx context.Context, _ *bot.Bot, update *models.Update) {
	if update.CallbackQuery != nil {
		a.handleCallback(ctx, update.CallbackQuery)
		return
	}
	if update.Message != nil {
		a.handleMessage(ctx, update.Message)
	}
}

func (a *App) handleMessage(ctx context.Context, msg *models.Message) {
	if msg.From == nil || msg.Chat.Type != models.ChatTypePrivate {
		return
	}

	if msg.From.ID == a.cfg.AdminID {
		a.handleAdminMessage(ctx, msg)
		return
	}

	a.handleUserMessage(ctx, msg)
}

func (a *App) handleAdminMessage(ctx context.Context, msg *models.Message) {
	switch {
	case msg.Text == "/start":
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   "Вы администратор предложки.\n\nКоманды:\n/blocked — список заблокированных пользователей",
		})
		return
	case msg.Text == "/blocked":
		a.sendBlockedList(ctx, msg.Chat.ID)
		return
	case msg.Text == "/cancel":
		a.setReplyTarget(0)
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   "Ответ отменён.",
		})
		return
	}

	targetUserID := a.getReplyTarget()
	if targetUserID == 0 {
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   "Используйте кнопку «Ответить» под предложкой или команду /blocked.",
		})
		return
	}
	_, err := a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: targetUserID,
		Text:   "Ответ от администратора:",
	})
	if err == nil {
		_, err = a.tg.CopyMessage(ctx, &bot.CopyMessageParams{
			ChatID:     targetUserID,
			FromChatID: msg.Chat.ID,
			MessageID:  msg.ID,
		})
	}

	a.setReplyTarget(0)

	if err != nil {
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   fmt.Sprintf("Не удалось отправить ответ пользователю %d: %v", targetUserID, err),
		})
		return
	}

	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: msg.Chat.ID,
		Text:   "Ответ отправлен.",
	})
}

func (a *App) handleUserMessage(ctx context.Context, msg *models.Message) {
	if msg.Text == "/start" {
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   "Привет! Отправь сюда любое контент который ты хочешь предложить, и я обязательно его рассмотрю и даже может быть отвечу!",
		})
		return
	}

	blocked, err := a.store.IsBlocked(msg.From.ID)
	if err != nil {
		log.Printf("check blocked error: %v", err)
		return
	}
	if blocked {
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   "Вы заблокированы и не можете отправлять предложения.",
		})
		return
	}
	if a.hasPendingSuggestion(msg.From.ID) {
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: msg.Chat.ID,
			Text:   "Сначала выберите, как подписать уже подготовленную предложку.",
		})
		return
	}

	if msg.MediaGroupID != "" {
		a.enqueueMediaGroup(msg)
		return
	}

	a.forwardSingleSuggestion(ctx, msg)
}

func (a *App) enqueueMediaGroup(msg *models.Message) {
	a.mu.Lock()
	defer a.mu.Unlock()

	buf, exists := a.mediaGroups[msg.MediaGroupID]
	if !exists {
		buf = &mediaGroupBuffer{}
		a.mediaGroups[msg.MediaGroupID] = buf
	}
	buf.messages = append(buf.messages, msg)

	if buf.timer != nil {
		buf.timer.Stop()
	}
	groupID := msg.MediaGroupID
	buf.timer = time.AfterFunc(mediaGroupFlushDelay, func() {
		a.flushMediaGroup(groupID)
	})
}

func (a *App) flushMediaGroup(groupID string) {
	a.mu.Lock()
	buf, exists := a.mediaGroups[groupID]
	if exists {
		delete(a.mediaGroups, groupID)
	}
	a.mu.Unlock()

	if !exists || len(buf.messages) == 0 {
		return
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	first := buf.messages[0]
	var media []models.InputMedia
	for _, m := range buf.messages {
		switch {
		case len(m.Photo) > 0:
			photo := m.Photo[len(m.Photo)-1]
			media = append(media, &models.InputMediaPhoto{
				Media:           photo.FileID,
				Caption:         m.Caption,
				CaptionEntities: m.CaptionEntities,
			})
		case m.Video != nil:
			media = append(media, &models.InputMediaVideo{
				Media:           m.Video.FileID,
				Caption:         m.Caption,
				CaptionEntities: m.CaptionEntities,
			})
		}
	}

	if len(media) == 0 {
		a.forwardSingleSuggestion(ctx, first)
		return
	}
	a.queueSuggestion(ctx, first.Chat.ID, buf.messages)
}

func (a *App) forwardSingleSuggestion(ctx context.Context, msg *models.Message) {
	a.queueSuggestion(ctx, msg.Chat.ID, []*models.Message{msg})
}

func (a *App) queueSuggestion(ctx context.Context, chatID int64, messages []*models.Message) {
	a.mu.Lock()
	a.pending[chatID] = &pendingSuggestion{messages: messages}
	a.mu.Unlock()
	a.sendPrivacyChoice(ctx, chatID)
}

func (a *App) hasPendingSuggestion(userID int64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, exists := a.pending[userID]
	return exists
}

func (a *App) sendPrivacyChoice(ctx context.Context, chatID int64) {
	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: chatID,
		Text:   "Как подписать вашу предложку?",
		ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: [][]models.InlineKeyboardButton{
			{{Text: "Моё имя и username", CallbackData: "privacy:name_username"}},
			{{Text: "Анонимно", CallbackData: "privacy:anonymous"}},
		}},
	})
}

func (a *App) sendPendingSuggestion(ctx context.Context, userID int64, mode string) {
	a.mu.Lock()
	pending, exists := a.pending[userID]
	if exists {
		delete(a.pending, userID)
	}
	a.mu.Unlock()
	if !exists || len(pending.messages) == 0 {
		return
	}

	first := pending.messages[0]
	var adminMsgIDs []int
	if len(pending.messages) == 1 {
		copied, err := a.tg.CopyMessage(ctx, &bot.CopyMessageParams{ChatID: a.cfg.AdminID, FromChatID: first.Chat.ID, MessageID: first.ID})
		if err != nil {
			log.Printf("copy suggestion error: %v", err)
			a.notifySuggestionError(ctx, first.Chat.ID)
			return
		}
		adminMsgIDs = []int{copied.ID}
	} else {
		var media []models.InputMedia
		for _, m := range pending.messages {
			switch {
			case len(m.Photo) > 0:
				photo := m.Photo[len(m.Photo)-1]
				media = append(media, &models.InputMediaPhoto{Media: photo.FileID, Caption: m.Caption, CaptionEntities: m.CaptionEntities})
			case m.Video != nil:
				media = append(media, &models.InputMediaVideo{Media: m.Video.FileID, Caption: m.Caption, CaptionEntities: m.CaptionEntities})
			}
		}
		sent, err := a.tg.SendMediaGroup(ctx, &bot.SendMediaGroupParams{ChatID: a.cfg.AdminID, Media: media})
		if err != nil {
			log.Printf("send media group error: %v", err)
			a.notifySuggestionError(ctx, first.Chat.ID)
			return
		}
		for _, m := range sent {
			adminMsgIDs = append(adminMsgIDs, m.ID)
		}
	}
	a.finalizeSuggestion(ctx, first, adminMsgIDs, mode)
}

func (a *App) notifySuggestionError(ctx context.Context, chatID int64) {
	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{ChatID: chatID, Text: "Не удалось отправить предложение. Попробуйте позже."})
}

func (a *App) finalizeSuggestion(ctx context.Context, userMsg *models.Message, adminMsgIDs []int, mode string) {
	fullName := buildFullName(userMsg.From)
	username := userMsg.From.Username

	sugID, err := a.store.SaveSuggestion(userMsg.From.ID, fullName, username, mode, adminMsgIDs, 0)
	if err != nil {
		log.Printf("save suggestion error: %v", err)
		return
	}

	panelText := formatAdminPanelText(sugID, userMsg.From.ID, fullName, username, mode)
	panelMsg, err := a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      a.cfg.AdminID,
		Text:        panelText,
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: suggestionKeyboard(sugID),
	})
	if err != nil {
		log.Printf("send admin panel error: %v", err)
		return
	}

	if err := a.store.UpdatePanelMessageID(sugID, panelMsg.ID); err != nil {
		log.Printf("update panel message id error: %v", err)
	}

	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: userMsg.Chat.ID,
		Text:   "Предложение отправлено администратору!",
	})
}
