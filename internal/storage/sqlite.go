package storage

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

type BlockedUser struct {
	UserID    int64
	FullName  string
	Username  string
	BlockedAt time.Time
}
type Suggestion struct {
	ID                  int64
	UserID              int64
	FullName            string
	Username            string
	AuthorMode          string
	AdminMessageIDs     []int
	AdminPanelMessageID int
	CreatedAt           time.Time
}
type Store struct {
	db *sql.DB
}

func New(dbPath string) (*Store, error) {
	if dir := filepath.Dir(dbPath); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}

	if err := initSchema(db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &Store{db: db}, nil
}
func (s *Store) Close() error {
	return s.db.Close()
}

func initSchema(db *sql.DB) error {
	const schema = `
	CREATE TABLE IF NOT EXISTS blocked_users (
		user_id INTEGER PRIMARY KEY,
		full_name TEXT NOT NULL,
		username TEXT NOT NULL DEFAULT '',
		author_mode TEXT NOT NULL DEFAULT 'name',
		blocked_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);

	CREATE TABLE IF NOT EXISTS suggestions (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		user_id INTEGER NOT NULL,
		full_name TEXT NOT NULL,
		username TEXT NOT NULL DEFAULT '',
		admin_message_ids TEXT NOT NULL,
		admin_panel_message_id INTEGER NOT NULL,
		created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
	);`

	if _, err := db.Exec(schema); err != nil {
		return fmt.Errorf("init schema: %w", err)
	}
	// Migrate databases created before author_mode was introduced.
	if _, err := db.Exec(`ALTER TABLE suggestions ADD COLUMN author_mode TEXT NOT NULL DEFAULT 'name'`); err != nil &&
		!strings.Contains(strings.ToLower(err.Error()), "duplicate column") {
		return fmt.Errorf("migrate suggestions schema: %w", err)
	}
	return nil
}
func (s *Store) IsBlocked(userID int64) (bool, error) {
	var exists int
	err := s.db.QueryRow(`SELECT 1 FROM blocked_users WHERE user_id = ?`, userID).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}
func (s *Store) BlockUser(userID int64, fullName, username string) error {
	_, err := s.db.Exec(
		`INSERT INTO blocked_users (user_id, full_name, username)
		 VALUES (?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET
		   full_name = excluded.full_name,
		   username = excluded.username,
		   blocked_at = CURRENT_TIMESTAMP`,
		userID, fullName, username,
	)
	return err
}
func (s *Store) UnblockUser(userID int64) error {
	_, err := s.db.Exec(`DELETE FROM blocked_users WHERE user_id = ?`, userID)
	return err
}
func (s *Store) ListBlockedUsers() ([]BlockedUser, error) {
	rows, err := s.db.Query(
		`SELECT user_id, full_name, username, blocked_at
		 FROM blocked_users
		 ORDER BY blocked_at DESC, user_id DESC`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var users []BlockedUser
	for rows.Next() {
		var u BlockedUser
		if err := rows.Scan(&u.UserID, &u.FullName, &u.Username, &u.BlockedAt); err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	return users, rows.Err()
}
func (s *Store) SaveSuggestion(userID int64, fullName, username, authorMode string, adminMsgIDs []int, panelMsgID int) (int64, error) {
	rawIDs, err := json.Marshal(adminMsgIDs)
	if err != nil {
		return 0, fmt.Errorf("marshal admin_message_ids: %w", err)
	}

	res, err := s.db.Exec(
		`INSERT INTO suggestions (user_id, full_name, username, author_mode, admin_message_ids, admin_panel_message_id)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		userID, fullName, username, authorMode, string(rawIDs), panelMsgID,
	)
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}
func (s *Store) UpdatePanelMessageID(id int64, panelMsgID int) error {
	_, err := s.db.Exec(`UPDATE suggestions SET admin_panel_message_id = ? WHERE id = ?`, panelMsgID, id)
	return err
}
func (s *Store) GetSuggestion(id int64) (*Suggestion, error) {
	var sug Suggestion
	var rawIDs string
	err := s.db.QueryRow(
		`SELECT id, user_id, full_name, username, author_mode, admin_message_ids, admin_panel_message_id, created_at
		 FROM suggestions WHERE id = ?`,
		id,
	).Scan(&sug.ID, &sug.UserID, &sug.FullName, &sug.Username, &sug.AuthorMode, &rawIDs, &sug.AdminPanelMessageID, &sug.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if err := json.Unmarshal([]byte(rawIDs), &sug.AdminMessageIDs); err != nil {
		return nil, fmt.Errorf("unmarshal admin_message_ids: %w", err)
	}
	return &sug, nil
}
func (s *Store) DeleteSuggestion(id int64) (*Suggestion, error) {
	sug, err := s.GetSuggestion(id)
	if err != nil || sug == nil {
		return sug, err
	}
	if _, err := s.db.Exec(`DELETE FROM suggestions WHERE id = ?`, id); err != nil {
		return nil, err
	}
	return sug, nil
}
