package main

import (
	"testing"
	"time"
)

func TestLoadConfig_RequiresBotToken(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "")
	t.Setenv("TELEGRAM_CHAT_ID", "123")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error when TELEGRAM_BOT_TOKEN is missing")
	}
}

func TestLoadConfig_RequiresChatID(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error when TELEGRAM_CHAT_ID is missing")
	}
}

func TestLoadConfig_Defaults(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "123")
	t.Setenv("HEALTH_URL", "")
	t.Setenv("POLL_INTERVAL", "")
	t.Setenv("FAILURE_THRESHOLD", "")
	t.Setenv("HTTP_TIMEOUT", "")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HealthURL != "http://127.0.0.1:8000/health" {
		t.Errorf("unexpected default HealthURL: %s", cfg.HealthURL)
	}
	if cfg.PollInterval != time.Minute {
		t.Errorf("unexpected default PollInterval: %s", cfg.PollInterval)
	}
	if cfg.FailureThreshold != 5 {
		t.Errorf("unexpected default FailureThreshold: %d", cfg.FailureThreshold)
	}
	if cfg.HTTPTimeout != 5*time.Second {
		t.Errorf("unexpected default HTTPTimeout: %s", cfg.HTTPTimeout)
	}
}

func TestLoadConfig_Overrides(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "123")
	t.Setenv("HEALTH_URL", "http://example.com/health")
	t.Setenv("POLL_INTERVAL", "30s")
	t.Setenv("FAILURE_THRESHOLD", "3")
	t.Setenv("HTTP_TIMEOUT", "2s")

	cfg, err := LoadConfig()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.HealthURL != "http://example.com/health" {
		t.Errorf("unexpected HealthURL: %s", cfg.HealthURL)
	}
	if cfg.PollInterval != 30*time.Second {
		t.Errorf("unexpected PollInterval: %s", cfg.PollInterval)
	}
	if cfg.FailureThreshold != 3 {
		t.Errorf("unexpected FailureThreshold: %d", cfg.FailureThreshold)
	}
	if cfg.HTTPTimeout != 2*time.Second {
		t.Errorf("unexpected HTTPTimeout: %s", cfg.HTTPTimeout)
	}
}

func TestLoadConfig_InvalidPollInterval(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "123")
	t.Setenv("POLL_INTERVAL", "not-a-duration")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for invalid POLL_INTERVAL")
	}
}

func TestLoadConfig_InvalidFailureThreshold(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "123")
	t.Setenv("FAILURE_THRESHOLD", "0")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for non-positive FAILURE_THRESHOLD")
	}
}

func TestLoadConfig_NonPositivePollInterval(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "123")
	t.Setenv("POLL_INTERVAL", "0s")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for non-positive POLL_INTERVAL")
	}
}

func TestLoadConfig_NonPositiveHTTPTimeout(t *testing.T) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "abc")
	t.Setenv("TELEGRAM_CHAT_ID", "123")
	t.Setenv("HTTP_TIMEOUT", "-1s")

	_, err := LoadConfig()
	if err == nil {
		t.Fatal("expected error for non-positive HTTP_TIMEOUT")
	}
}
