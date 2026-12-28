package main

import (
	"context"
	"errors"
	"log"
	"os"

	"ai-nutrition/backend/internal/cache"
	"ai-nutrition/backend/internal/config"
	"ai-nutrition/backend/internal/database"
	"ai-nutrition/backend/internal/modules/report"
	"ai-nutrition/backend/internal/server"
	"github.com/joho/godotenv"
)

func main() {
	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		log.Fatal("could not load backend .env")
	}
	cfg := config.Load()

	db, err := database.Connect(cfg)
	if err != nil {
		log.Fatalf("database connection failed: %v", err)
	}

	if err := database.Migrate(db); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	if err := database.Seed(db); err != nil {
		log.Fatalf("database seed failed: %v", err)
	}

	redisClient := cache.Connect(cfg)
	app := server.New(cfg, db, redisClient)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go report.NewService(db).RunScheduler(ctx)

	if err := app.Run(":" + cfg.AppPort); err != nil {
		log.Fatalf("server stopped: %v", err)
	}
}
