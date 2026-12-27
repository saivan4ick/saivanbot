package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"saivanbot/internal/bot"
	"saivanbot/internal/config"
	"saivanbot/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	store, err := storage.New(cfg.DBPath)
	if err != nil {
		log.Fatalf("storage error: %v", err)
	}
	defer func() {
		if err := store.Close(); err != nil {
			log.Printf("close storage error: %v", err)
		}
	}()

	app, err := bot.New(cfg, store)
	if err != nil {
		log.Fatalf("bot init error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	app.Run(ctx)
}
