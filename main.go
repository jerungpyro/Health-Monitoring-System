package main

import (
	"context"
	"log"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	cfg, err := LoadConfig()
	if err != nil {
		log.Fatalf("config error: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	checker := NewChecker(cfg.HealthURL, cfg.HTTPTimeout)
	notifier := NewNotifier(cfg.TelegramBotToken, cfg.TelegramChatID)
	monitor := NewMonitor(checker, notifier, cfg.FailureThreshold)

	log.Printf("kowaja-healthcheck-agent starting: url=%s interval=%s threshold=%d",
		cfg.HealthURL, cfg.PollInterval, cfg.FailureThreshold)

	ticker := time.NewTicker(cfg.PollInterval)
	defer ticker.Stop()

	monitor.Tick(ctx)

	for {
		select {
		case <-ctx.Done():
			log.Println("shutting down")
			return
		case <-ticker.C:
			monitor.Tick(ctx)
		}
	}
}
