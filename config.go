package main

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	TelegramBotToken string
	TelegramChatID   string
	HealthURL        string
	PollInterval     time.Duration
	FailureThreshold int
	HTTPTimeout      time.Duration
}

func LoadConfig() (Config, error) {
	cfg := Config{
		HealthURL:        "http://127.0.0.1:8000/health",
		PollInterval:     time.Minute,
		FailureThreshold: 5,
		HTTPTimeout:      5 * time.Second,
	}

	cfg.TelegramBotToken = os.Getenv("TELEGRAM_BOT_TOKEN")
	if cfg.TelegramBotToken == "" {
		return Config{}, fmt.Errorf("TELEGRAM_BOT_TOKEN is required")
	}

	cfg.TelegramChatID = os.Getenv("TELEGRAM_CHAT_ID")
	if cfg.TelegramChatID == "" {
		return Config{}, fmt.Errorf("TELEGRAM_CHAT_ID is required")
	}

	if v := os.Getenv("HEALTH_URL"); v != "" {
		cfg.HealthURL = v
	}

	if v := os.Getenv("POLL_INTERVAL"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid POLL_INTERVAL %q: %w", v, err)
		}
		if d <= 0 {
			return Config{}, fmt.Errorf("invalid POLL_INTERVAL %q: must be positive", v)
		}
		cfg.PollInterval = d
	}

	if v := os.Getenv("FAILURE_THRESHOLD"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return Config{}, fmt.Errorf("invalid FAILURE_THRESHOLD %q: must be a positive integer", v)
		}
		cfg.FailureThreshold = n
	}

	if v := os.Getenv("HTTP_TIMEOUT"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			return Config{}, fmt.Errorf("invalid HTTP_TIMEOUT %q: %w", v, err)
		}
		if d <= 0 {
			return Config{}, fmt.Errorf("invalid HTTP_TIMEOUT %q: must be positive", v)
		}
		cfg.HTTPTimeout = d
	}

	return cfg, nil
}
