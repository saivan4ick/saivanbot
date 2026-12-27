package bot

import (
	"context"
	"fmt"
	"html"
	"log"
	"strconv"
	"strings"

	"github.com/go-telegram/bot"
	"github.com/go-telegram/bot/models"

	"saivanbot/internal/storage"
)

func (a *App) handleCallback(ctx context.Context, cb *models.CallbackQuery) {
	parts := strings.SplitN(cb.Data, ":", 2)
	if len(parts) == 2 && parts[0] == "privacy" {
		mode := parts[1]
		if mode != "name_username" && mode != "anonymous" {
			_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID, Text: "Неизвестный вариант."})
			return
		}
		a.sendPendingSuggestion(ctx, cb.From.ID, mode)
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID, Text: "Выбор сохранён."})
		return
	}

	if cb.From.ID != a.cfg.AdminID {
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
			CallbackQueryID: cb.ID,
			Text:            "Недостаточно прав.",
			ShowAlert:       true,
		})
		return
	}

	if len(parts) != 2 {
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID})
		return
	}

	action := parts[0]
	id, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil {
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID})
		return
	}

	switch action {
	case "reply":
		a.onReplyCallback(ctx, cb, id)
	case "delete":
		a.onDeleteCallback(ctx, cb, id)
	case "block":
		a.onBlockCallback(ctx, cb, id)
	case "unblock":
		a.onUnblockCallback(ctx, cb, id)
	default:
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID})
	}
}

func (a *App) onReplyCallback(ctx context.Context, cb *models.CallbackQuery, sugID int64) {
	sug, err := a.store.GetSuggestion(sugID)
	if err != nil || sug == nil {
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
			CallbackQueryID: cb.ID,
			Text:            "Предложка не найдена.",
			ShowAlert:       true,
		})
		return
	}

	a.setReplyTarget(sug.UserID)
	_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{CallbackQueryID: cb.ID})
	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: a.cfg.AdminID,
		Text: fmt.Sprintf(
			"Отправьте ответ для %s.\nДля отмены нажмите /cancel.",
			authorLabel(sug),
		),
		ParseMode: models.ParseModeHTML,
	})
}

func (a *App) onDeleteCallback(ctx context.Context, cb *models.CallbackQuery, sugID int64) {
	sug, err := a.store.DeleteSuggestion(sugID)
	if err != nil || sug == nil {
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
			CallbackQueryID: cb.ID,
			Text:            "Предложка уже удалена.",
		})
		return
	}

	msgIDs := make([]int, 0, len(sug.AdminMessageIDs)+1)
	msgIDs = append(msgIDs, sug.AdminMessageIDs...)
	if sug.AdminPanelMessageID != 0 {
		msgIDs = append(msgIDs, sug.AdminPanelMessageID)
	}

	if len(msgIDs) > 0 {
		_, err = a.tg.DeleteMessages(ctx, &bot.DeleteMessagesParams{
			ChatID:     a.cfg.AdminID,
			MessageIDs: msgIDs,
		})
		if err != nil {
			log.Printf("delete messages error: %v", err)
		}
	}

	_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: cb.ID,
		Text:            "Предложка удалена.",
	})
}

func (a *App) onBlockCallback(ctx context.Context, cb *models.CallbackQuery, sugID int64) {
	sug, err := a.store.GetSuggestion(sugID)
	if err != nil || sug == nil {
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
			CallbackQueryID: cb.ID,
			Text:            "Предложка не найдена.",
			ShowAlert:       true,
		})
		return
	}

	if err := a.store.BlockUser(sug.UserID, sug.FullName, sug.Username); err != nil {
		log.Printf("block user error: %v", err)
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
			CallbackQueryID: cb.ID,
			Text:            "Ошибка при блокировке.",
			ShowAlert:       true,
		})
		return
	}

	_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: cb.ID,
		Text:            "Пользователь заблокирован.",
	})
	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID: a.cfg.AdminID,
		Text: fmt.Sprintf(
			"Пользователь %s заблокирован. Разблокировать можно через /blocked.",
			authorLabel(sug),
		),
		ParseMode: models.ParseModeHTML,
	})
}

func (a *App) onUnblockCallback(ctx context.Context, cb *models.CallbackQuery, userID int64) {
	if err := a.store.UnblockUser(userID); err != nil {
		log.Printf("unblock user error: %v", err)
		_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
			CallbackQueryID: cb.ID,
			Text:            "Ошибка при разблокировке.",
			ShowAlert:       true,
		})
		return
	}

	_, _ = a.tg.AnswerCallbackQuery(ctx, &bot.AnswerCallbackQueryParams{
		CallbackQueryID: cb.ID,
		Text:            "Пользователь разблокирован.",
	})

	if cb.Message.Message != nil {
		_, _ = a.tg.DeleteMessage(ctx, &bot.DeleteMessageParams{
			ChatID:    cb.Message.Message.Chat.ID,
			MessageID: cb.Message.Message.ID,
		})
	}
	a.sendBlockedList(ctx, a.cfg.AdminID)
}

func (a *App) sendBlockedList(ctx context.Context, chatID int64) {
	users, err := a.store.ListBlockedUsers()
	if err != nil {
		log.Printf("list blocked users error: %v", err)
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Не удалось загрузить список заблокированных.",
		})
		return
	}

	if len(users) == 0 {
		_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
			ChatID: chatID,
			Text:   "Список заблокированных пользователей пуст.",
		})
		return
	}

	var b strings.Builder
	b.WriteString("<b>Заблокированные пользователи:</b>\n\n")
	var rows [][]models.InlineKeyboardButton

	for _, u := range users {
		label := html.EscapeString(u.FullName)
		if u.Username != "" {
			label += fmt.Sprintf(" (@%s)", html.EscapeString(u.Username))
		}
		b.WriteString(fmt.Sprintf("• %s — <code>%d</code>\n", label, u.UserID))

		btnText := fmt.Sprintf("Разблокировать %s", u.FullName)
		rows = append(rows, []models.InlineKeyboardButton{
			{Text: btnText, CallbackData: fmt.Sprintf("unblock:%d", u.UserID)},
		})
	}

	_, _ = a.tg.SendMessage(ctx, &bot.SendMessageParams{
		ChatID:      chatID,
		Text:        b.String(),
		ParseMode:   models.ParseModeHTML,
		ReplyMarkup: &models.InlineKeyboardMarkup{InlineKeyboard: rows},
	})
}

func (a *App) setReplyTarget(userID int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.replyTargetID = userID
}

func (a *App) getReplyTarget() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.replyTargetID
}

func suggestionKeyboard(sugID int64) *models.InlineKeyboardMarkup {
	return &models.InlineKeyboardMarkup{
		InlineKeyboard: [][]models.InlineKeyboardButton{
			{
				{Text: "Ответить", CallbackData: fmt.Sprintf("reply:%d", sugID)},
				{Text: "Удалить", CallbackData: fmt.Sprintf("delete:%d", sugID)},
			},
			{
				{Text: "Заблокировать", CallbackData: fmt.Sprintf("block:%d", sugID)},
			},
		},
	}
}

func buildFullName(u *models.User) string {
	name := strings.TrimSpace(u.FirstName + " " + u.LastName)
	if name == "" {
		return strconv.FormatInt(u.ID, 10)
	}
	return name
}

func authorLabel(sug *storage.Suggestion) string {
	switch sug.AuthorMode {
	case "name_username":
		label := html.EscapeString(sug.FullName)
		if sug.Username != "" {
			label += fmt.Sprintf(" (@%s)", html.EscapeString(sug.Username))
		}
		return label
	case "id":
		return fmt.Sprintf("ID <code>%d</code>", sug.UserID)
	case "username":
		if sug.Username != "" {
			return "@" + html.EscapeString(sug.Username)
		}
		return "пользователя без username"
	case "anonymous":
		return "анонимного пользователя"
	default:
		return html.EscapeString(sug.FullName)
	}
}

func formatAdminPanelText(sugID, userID int64, fullName, username, mode string) string {
	sug := &storage.Suggestion{UserID: userID, FullName: fullName, Username: username, AuthorMode: mode}
	return fmt.Sprintf("<b>Предложка #%d</b>\nОт: %s", sugID, authorLabel(sug))
}
