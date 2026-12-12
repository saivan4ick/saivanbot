package config

import (
	"fmt"
	"os"
	"strconv"
	"github.com/joho/godotenv"
)
type Config struct {
	BotToken string
	AdminID  int64
	DBPath   string
}
func Load() (*Config, error) {
	_ = godotenv.Load()

	token := os.Getenv("BOT_TOKEN")
	if token == "" {
		return nil, fmt.Errorf("BOT_TOKEN is required")
	}

	adminStr := os.Getenv("ADMIN_ID")
	if adminStr == "" {
		return nil, fmt.Errorf("ADMIN_ID is required")
	}
	adminID, err := strconv.ParseInt(adminStr, 10, 64)
	if err != nil {
		return nil, fmt.Errorf("invalid ADMIN_ID: %w", err)
	}

	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = "data/bot.db"
	}

	return &Config{
		BotToken: token,
		AdminID:  adminID,
		DBPath:   dbPath,
	}, nil
}
