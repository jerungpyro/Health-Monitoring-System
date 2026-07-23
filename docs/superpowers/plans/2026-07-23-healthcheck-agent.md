# KOWAJA Health-Check Agent Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build a Go binary that polls the KOWAJA backend's `/health` endpoint every minute and sends a Telegram alert on each up→down and down→up transition.

**Architecture:** Single Go package, five source files split by concern (`config.go`, `checker.go`, `telegram.go`, `monitor.go`, `main.go`), each with its own test file. `monitor.go` depends on `checker.go`'s `Result` type and consumes `telegram.go`'s `Notifier` through a small local interface, so it can be unit-tested with fakes instead of real network calls.

**Tech Stack:** Go (module `kowaja-healthcheck-agent`, `go 1.22` directive, toolchain installed is 1.26.5), standard library only (`net/http`, `context`, `time`, `encoding/json`, `os/signal`) — no third-party dependencies.

## Global Constraints

- Module name: `kowaja-healthcheck-agent`.
- No third-party dependencies — standard library only.
- Config via environment variables only, no config file. Required: `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`. Optional with defaults: `HEALTH_URL` (`http://127.0.0.1:8000/health`), `POLL_INTERVAL` (`1m`), `FAILURE_THRESHOLD` (`5`), `HTTP_TIMEOUT` (`5s`).
- Health classification: HTTP `200` + body `{"status":"ok"}` → Success; HTTP `429` → RateLimited (treated as alive, not a failure); anything else (5xx, connection refused, timeout, malformed body) → Failure.
- State machine: `Unknown` → `Up`/`Down`. No alert on startup baseline. `Down` requires `FAILURE_THRESHOLD` consecutive `Failure` results. Recovery alert fires on first `Success`/`RateLimited` after `Down`, includes outage duration.
- Telegram delivery: bounded retry with exponential backoff (5 attempts, ~60s total), no fallback channel — log and continue if all retries fail.
- Deployment: host systemd service only (not containerized) — reaches backend at `http://127.0.0.1:8000/health`.
- Go toolchain for this session: `C:\Program Files\Go\bin\go.exe` (not yet on the persistent PATH used by tool calls — always invoke by full path or refresh `$env:Path` first in PowerShell).

---

### Task 1: Project scaffolding

**Files:**
- Create: `go.mod`
- Create: `.gitignore`

**Interfaces:**
- Consumes: nothing
- Produces: a buildable empty Go module named `kowaja-healthcheck-agent` for all later tasks to add files to

- [ ] **Step 1: Create `go.mod`**

```
module kowaja-healthcheck-agent

go 1.22
```

- [ ] **Step 2: Create `.gitignore`**

```
/kowaja-healthcheck-agent
/kowaja-healthcheck-agent.exe
*.test
*.out
```

- [ ] **Step 3: Verify the module is recognized**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" env GOMOD`
Expected: prints the full path to `go.mod` in this directory (not `NUL` / empty).

- [ ] **Step 4: Commit**

```bash
git add go.mod .gitignore
git commit -m "chore: initialize Go module for health-check agent"
```

---

### Task 2: Config loader

**Files:**
- Create: `config.go`
- Test: `config_test.go`

**Interfaces:**
- Consumes: nothing
- Produces: `type Config struct` with fields `TelegramBotToken, TelegramChatID, HealthURL string`, `PollInterval, HTTPTimeout time.Duration`, `FailureThreshold int`; `func LoadConfig() (Config, error)` — later tasks (`main.go`) call this to get all runtime settings.

- [ ] **Step 1: Write the failing tests**

Create `config_test.go`:

```go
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
```

- [ ] **Step 2: Run tests to verify they fail**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestLoadConfig -v`
Expected: FAIL — build fails with `undefined: LoadConfig` (and `Config`), since `config.go` doesn't exist yet.

- [ ] **Step 3: Write the implementation**

Create `config.go`:

```go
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
		cfg.HTTPTimeout = d
	}

	return cfg, nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestLoadConfig -v`
Expected: PASS for all six `TestLoadConfig_*` tests.

- [ ] **Step 5: Commit**

```bash
git add config.go config_test.go
git commit -m "feat: add environment-variable config loader"
```

---

### Task 3: Health checker

**Files:**
- Create: `checker.go`
- Test: `checker_test.go`

**Interfaces:**
- Consumes: nothing
- Produces: `type Result int` with values `Success`, `RateLimited`, `Failure` and method `(Result) String() string`; `type Checker struct`; `func NewChecker(url string, timeout time.Duration) *Checker`; `func (c *Checker) Check(ctx context.Context) (Result, error)` — `monitor.go` (Task 5) consumes `Result` and the `Check` method signature; `main.go` (Task 6) consumes `NewChecker`.

- [ ] **Step 1: Write the failing tests**

Create `checker_test.go`:

```go
package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestChecker_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != Success {
		t.Errorf("expected Success, got %v", result)
	}
}

func TestChecker_RateLimited(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != RateLimited {
		t.Errorf("expected RateLimited, got %v", result)
	}
}

func TestChecker_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}

func TestChecker_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	checker := NewChecker(server.URL, 10*time.Millisecond)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}

func TestChecker_ConnectionRefused(t *testing.T) {
	checker := NewChecker("http://127.0.0.1:1", time.Second)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected connection error")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}

func TestChecker_UnexpectedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"degraded"}`))
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected error for unexpected status field")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestChecker -v`
Expected: FAIL — build fails with `undefined: NewChecker` (and `Success`/`RateLimited`/`Failure`), since `checker.go` doesn't exist yet.

- [ ] **Step 3: Write the implementation**

Create `checker.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Result int

const (
	Success Result = iota
	RateLimited
	Failure
)

func (r Result) String() string {
	switch r {
	case Success:
		return "success"
	case RateLimited:
		return "rate_limited"
	case Failure:
		return "failure"
	default:
		return "unknown"
	}
}

type Checker struct {
	url    string
	client *http.Client
}

func NewChecker(url string, timeout time.Duration) *Checker {
	return &Checker{
		url:    url,
		client: &http.Client{Timeout: timeout},
	}
}

type healthBody struct {
	Status string `json:"status"`
}

func (c *Checker) Check(ctx context.Context) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return Failure, fmt.Errorf("build request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return Failure, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		var body healthBody
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return Failure, fmt.Errorf("decode body: %w", err)
		}
		if body.Status != "ok" {
			return Failure, fmt.Errorf("unexpected status field: %q", body.Status)
		}
		return Success, nil
	case http.StatusTooManyRequests:
		return RateLimited, nil
	default:
		return Failure, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestChecker -v`
Expected: PASS for all six `TestChecker_*` tests.

- [ ] **Step 5: Commit**

```bash
git add checker.go checker_test.go
git commit -m "feat: add health endpoint checker with result classification"
```

---

### Task 4: Telegram notifier

**Files:**
- Create: `telegram.go`
- Test: `telegram_test.go`

**Interfaces:**
- Consumes: nothing
- Produces: `type Notifier struct` (unexported fields `apiBase, token, chatID string`, `client *http.Client`, `maxAttempts int`, `baseDelay time.Duration`); `func NewNotifier(token, chatID string) *Notifier`; `func (n *Notifier) Send(ctx context.Context, text string) error` — `monitor.go` (Task 5) consumes the `Send` method signature; `main.go` (Task 6) consumes `NewNotifier`.

- [ ] **Step 1: Write the failing tests**

Create `telegram_test.go`:

```go
package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestNotifier_SendsExpectedPayload(t *testing.T) {
	var gotBody sendMessageRequest
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 1

	if err := n.Send(context.Background(), "hello"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/botTESTTOKEN/sendMessage" {
		t.Errorf("unexpected path: %s", gotPath)
	}
	if gotBody.ChatID != "12345" || gotBody.Text != "hello" {
		t.Errorf("unexpected body: %+v", gotBody)
	}
}

func TestNotifier_RetriesThenSucceeds(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 5
	n.baseDelay = time.Millisecond

	if err := n.Send(context.Background(), "hello"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}

func TestNotifier_GivesUpAfterMaxAttempts(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 3
	n.baseDelay = time.Millisecond

	err := n.Send(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestNotifier -v`
Expected: FAIL — build fails with `undefined: NewNotifier` (and `sendMessageRequest`), since `telegram.go` doesn't exist yet.

- [ ] **Step 3: Write the implementation**

Create `telegram.go`:

```go
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Notifier struct {
	apiBase     string
	token       string
	chatID      string
	client      *http.Client
	maxAttempts int
	baseDelay   time.Duration
}

func NewNotifier(token, chatID string) *Notifier {
	return &Notifier{
		apiBase:     "https://api.telegram.org",
		token:       token,
		chatID:      chatID,
		client:      &http.Client{Timeout: 10 * time.Second},
		maxAttempts: 5,
		baseDelay:   4 * time.Second,
	}
}

type sendMessageRequest struct {
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

func (n *Notifier) Send(ctx context.Context, text string) error {
	url := fmt.Sprintf("%s/bot%s/sendMessage", n.apiBase, n.token)

	var lastErr error
	for attempt := 0; attempt < n.maxAttempts; attempt++ {
		if attempt > 0 {
			delay := n.baseDelay * time.Duration(1<<uint(attempt-1))
			select {
			case <-time.After(delay):
			case <-ctx.Done():
				return ctx.Err()
			}
		}

		lastErr = n.attempt(ctx, url, text)
		if lastErr == nil {
			return nil
		}
	}
	return fmt.Errorf("send message after %d attempts: %w", n.maxAttempts, lastErr)
}

func (n *Notifier) attempt(ctx context.Context, url, text string) error {
	payload, err := json.Marshal(sendMessageRequest{ChatID: n.chatID, Text: text})
	if err != nil {
		return fmt.Errorf("marshal payload: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram API returned status %d", resp.StatusCode)
	}
	return nil
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestNotifier -v`
Expected: PASS for all three `TestNotifier_*` tests.

- [ ] **Step 5: Commit**

```bash
git add telegram.go telegram_test.go
git commit -m "feat: add Telegram notifier with bounded retry"
```

---

### Task 5: Monitor state machine

**Files:**
- Create: `monitor.go`
- Test: `monitor_test.go`

**Interfaces:**
- Consumes: `Result`, `Success`, `RateLimited`, `Failure` from `checker.go` (Task 3); the `Send(ctx context.Context, text string) error` method signature satisfied by `*Notifier` from `telegram.go` (Task 4)
- Produces: `type HealthChecker interface { Check(ctx context.Context) (Result, error) }`; `type AlertSender interface { Send(ctx context.Context, text string) error }`; `type Monitor struct`; `func NewMonitor(checker HealthChecker, notifier AlertSender, threshold int) *Monitor`; `func (m *Monitor) Tick(ctx context.Context)` — `main.go` (Task 6) consumes `NewMonitor` and `Tick`.

- [ ] **Step 1: Write the failing tests**

Create `monitor_test.go`:

```go
package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeChecker struct {
	results []Result
	i       int
}

func (f *fakeChecker) Check(ctx context.Context) (Result, error) {
	r := f.results[f.i]
	f.i++
	return r, nil
}

type fakeNotifier struct {
	messages []string
}

func (f *fakeNotifier) Send(ctx context.Context, text string) error {
	f.messages = append(f.messages, text)
	return nil
}

func TestMonitor_NoAlertOnHealthyStartup(t *testing.T) {
	checker := &fakeChecker{results: []Result{Success, Success, Success}}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 3; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 0 {
		t.Fatalf("expected no alerts, got %v", notifier.messages)
	}
}

func TestMonitor_DownAfterThresholdFailures(t *testing.T) {
	results := make([]Result, 5)
	for i := range results {
		results[i] = Failure
	}
	checker := &fakeChecker{results: results}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 4; i++ {
		m.Tick(context.Background())
	}
	if len(notifier.messages) != 0 {
		t.Fatalf("expected no alert before threshold, got %v", notifier.messages)
	}

	m.Tick(context.Background())
	if len(notifier.messages) != 1 {
		t.Fatalf("expected 1 alert at threshold, got %v", notifier.messages)
	}
	if !strings.Contains(notifier.messages[0], "DOWN") {
		t.Fatalf("expected DOWN alert, got %q", notifier.messages[0])
	}
}

func TestMonitor_CounterResetsBelowThreshold(t *testing.T) {
	checker := &fakeChecker{results: []Result{
		Failure, Failure, Failure, Failure, Success,
		Failure, Failure, Failure, Failure, Failure,
	}}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 10; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 1 {
		t.Fatalf("expected exactly 1 alert (counter should reset), got %v", notifier.messages)
	}
}

func TestMonitor_RecoveryAlertAfterDown(t *testing.T) {
	results := []Result{Failure, Failure, Failure, Failure, Failure, Success}
	checker := &fakeChecker{results: results}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 6; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 2 {
		t.Fatalf("expected DOWN + UP alerts, got %v", notifier.messages)
	}
	if !strings.Contains(notifier.messages[1], "UP") {
		t.Fatalf("expected UP alert, got %q", notifier.messages[1])
	}
}

func TestMonitor_RateLimitedCountsAsAlive(t *testing.T) {
	checker := &fakeChecker{results: []Result{
		Failure, Failure, Failure, Failure, RateLimited,
		Failure, Failure, Failure, Failure, Failure,
	}}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 10; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 1 {
		t.Fatalf("expected exactly 1 alert (rate-limited resets counter), got %v", notifier.messages)
	}
}

func TestMonitor_RecoveryMessageIncludesDuration(t *testing.T) {
	results := []Result{Failure, Failure, Failure, Failure, Failure, Success}
	checker := &fakeChecker{results: results}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	start := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	tickTimes := []time.Time{
		start,
		start.Add(1 * time.Minute),
		start.Add(2 * time.Minute),
		start.Add(3 * time.Minute),
		start.Add(4 * time.Minute),
		start.Add(9 * time.Minute),
	}
	idx := 0
	m.now = func() time.Time { return tickTimes[idx] }

	for i := range tickTimes {
		idx = i
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 2 {
		t.Fatalf("expected DOWN + UP alerts, got %v", notifier.messages)
	}
	if !strings.Contains(notifier.messages[1], "5m0s") {
		t.Fatalf("expected duration 5m0s in recovery message, got %q", notifier.messages[1])
	}
}
```

- [ ] **Step 2: Run tests to verify they fail**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestMonitor -v`
Expected: FAIL — build fails with `undefined: NewMonitor`, since `monitor.go` doesn't exist yet.

- [ ] **Step 3: Write the implementation**

Create `monitor.go`:

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"
)

type state int

const (
	stateUnknown state = iota
	stateUp
	stateDown
)

type HealthChecker interface {
	Check(ctx context.Context) (Result, error)
}

type AlertSender interface {
	Send(ctx context.Context, text string) error
}

type Monitor struct {
	checker   HealthChecker
	notifier  AlertSender
	threshold int
	now       func() time.Time

	state            state
	consecutiveFails int
	downSince        time.Time
}

func NewMonitor(checker HealthChecker, notifier AlertSender, threshold int) *Monitor {
	return &Monitor{
		checker:   checker,
		notifier:  notifier,
		threshold: threshold,
		now:       time.Now,
		state:     stateUnknown,
	}
}

func (m *Monitor) Tick(ctx context.Context) {
	result, err := m.checker.Check(ctx)
	if err != nil {
		log.Printf("health check error: %v", err)
	}

	switch result {
	case Success, RateLimited:
		m.consecutiveFails = 0
		switch m.state {
		case stateUnknown:
			m.state = stateUp
		case stateDown:
			downFor := m.now().Sub(m.downSince).Round(time.Second)
			m.state = stateUp
			m.alert(ctx, fmt.Sprintf(
				"KOWAJA backend is back UP at %s (was down for %s)",
				m.now().Format(time.RFC3339), downFor,
			))
		}
	case Failure:
		m.consecutiveFails++
		if m.state != stateDown && m.consecutiveFails >= m.threshold {
			m.downSince = m.now()
			m.state = stateDown
			m.alert(ctx, fmt.Sprintf(
				"KOWAJA backend is DOWN as of %s (%d consecutive failed checks)",
				m.now().Format(time.RFC3339), m.consecutiveFails,
			))
		}
	}
}

func (m *Monitor) alert(ctx context.Context, text string) {
	if err := m.notifier.Send(ctx, text); err != nil {
		log.Printf("failed to send telegram alert: %v", err)
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -run TestMonitor -v`
Expected: PASS for all six `TestMonitor_*` tests.

- [ ] **Step 5: Commit**

```bash
git add monitor.go monitor_test.go
git commit -m "feat: add up/down state machine with debounce and recovery alerts"
```

---

### Task 6: main.go wiring

**Files:**
- Create: `main.go`

**Interfaces:**
- Consumes: `LoadConfig() (Config, error)` (Task 2); `NewChecker(url string, timeout time.Duration) *Checker` (Task 3); `NewNotifier(token, chatID string) *Notifier` (Task 4); `NewMonitor(checker HealthChecker, notifier AlertSender, threshold int) *Monitor` and `(m *Monitor) Tick(ctx context.Context)` (Task 5)
- Produces: `func main()` — the runnable binary entrypoint

There's no unit test for `main()` itself (it's a thin wiring layer over already-tested components); verification is a build + manual smoke test.

- [ ] **Step 1: Write the implementation**

Create `main.go`:

```go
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
```

- [ ] **Step 2: Build the binary**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" build -o kowaja-healthcheck-agent.exe .`
Expected: builds with no errors, produces `kowaja-healthcheck-agent.exe`.

- [ ] **Step 3: Manual smoke test**

Run the agent directly with a deliberately-unreachable `HEALTH_URL` and dummy Telegram creds,
confirm it logs poll failures and does not crash for at least one poll cycle:

```powershell
$env:TELEGRAM_BOT_TOKEN = "dummy"
$env:TELEGRAM_CHAT_ID = "dummy"
$env:HEALTH_URL = "http://127.0.0.1:1/health"
$env:POLL_INTERVAL = "2s"
$proc = Start-Process -FilePath ".\kowaja-healthcheck-agent.exe" -NoNewWindow -PassThru -RedirectStandardOutput smoke-out.log -RedirectStandardError smoke-err.log
Start-Sleep -Seconds 5
Stop-Process -Id $proc.Id -Force
Get-Content smoke-err.log
Remove-Item Env:\TELEGRAM_BOT_TOKEN, Env:\TELEGRAM_CHAT_ID, Env:\HEALTH_URL, Env:\POLL_INTERVAL
Remove-Item smoke-out.log, smoke-err.log
```

Expected: `smoke-err.log` shows the startup log line followed by at least one `health check error:` line (connection refused), and no panic/stack trace. The process must still be running when `Stop-Process` is called (i.e., it didn't crash on its own).

- [ ] **Step 4: Commit**

```bash
git add main.go
git commit -m "feat: wire config, checker, notifier, and monitor into a runnable agent"
```

---

### Task 7: Deployment artifacts

**Files:**
- Create: `README.md`
- Create: `systemd/kowaja-healthcheck-agent.service`
- Create: `env.example`

**Interfaces:**
- Consumes: binary name `kowaja-healthcheck-agent` (Task 1/6); env var names `TELEGRAM_BOT_TOKEN`, `TELEGRAM_CHAT_ID`, `HEALTH_URL`, `POLL_INTERVAL`, `FAILURE_THRESHOLD`, `HTTP_TIMEOUT` (Task 2)
- Produces: operator-facing docs and the systemd unit; nothing later depends on these programmatically

- [ ] **Step 1: Create `env.example`**

```
# Required
TELEGRAM_BOT_TOKEN=123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11
TELEGRAM_CHAT_ID=123456789

# Optional overrides (defaults shown)
#HEALTH_URL=http://127.0.0.1:8000/health
#POLL_INTERVAL=1m
#FAILURE_THRESHOLD=5
#HTTP_TIMEOUT=5s
```

- [ ] **Step 2: Create `systemd/kowaja-healthcheck-agent.service`**

```
[Unit]
Description=KOWAJA Health-Check Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=/etc/kowaja-healthcheck-agent/env
ExecStart=/usr/local/bin/kowaja-healthcheck-agent
Restart=always
RestartSec=15
User=nobody
NoNewPrivileges=true

[Install]
WantedBy=multi-user.target
```

- [ ] **Step 3: Create `README.md`**

```markdown
# KOWAJA Health-Check Agent

Polls the KOWAJA backend's `/health` endpoint every minute from the same VM and sends a
Telegram alert when the backend goes down, and again when it recovers. Outbound-only: no
inbound connectivity is required, so it works behind the VM's inbound firewall block.

## How it works

- GETs `http://127.0.0.1:8000/health` once per minute (configurable).
- Treats `200` + `{"status":"ok"}` as healthy, `429` as alive-but-rate-limited, and anything
  else (5xx, timeout, connection refused) as a failure.
- After 5 consecutive failures (configurable), declares the backend DOWN and sends a Telegram
  alert. Sends a recovery alert (with outage duration) on the first non-failure poll after
  that.
- This is a liveness check only — it does not verify the database. A `200` means the web
  process is alive, not that the whole application is fully functional.

## Build

Cross-compile from any machine with Go 1.22+ installed; the VM only needs the resulting
binary, not a Go installation:

```bash
GOOS=linux GOARCH=amd64 go build -o kowaja-healthcheck-agent .
```

## Set up the Telegram bot

1. In Telegram, message [@BotFather](https://t.me/BotFather) and send `/newbot`. Follow the
   prompts to name the bot; BotFather returns a bot token that looks like
   `123456:ABC-DEF1234ghIkl-zyx57W2v1u123ew11`. This is your `TELEGRAM_BOT_TOKEN`.
2. Start a chat with your new bot (search for its username and send it any message) so it's
   allowed to message you back.
3. Get your chat ID: visit
   `https://api.telegram.org/bot<YOUR_TOKEN>/getUpdates` in a browser after sending the bot a
   message, and read the `chat.id` field from the JSON response. This is your
   `TELEGRAM_CHAT_ID`.
4. **Before deploying, verify the VM can reach Telegram at all** — its firewall blocks inbound
   connections, and outbound HTTPS to `api.telegram.org:443` has not yet been confirmed to be
   allowed by egress rules. From the VM: `curl -I https://api.telegram.org`. If this fails,
   alerts will never be delivered no matter how correctly the agent is configured.

## Install on the VM

```bash
# Copy the binary
sudo cp kowaja-healthcheck-agent /usr/local/bin/kowaja-healthcheck-agent
sudo chmod +x /usr/local/bin/kowaja-healthcheck-agent

# Create the environment file (copy env.example and fill in real values)
sudo mkdir -p /etc/kowaja-healthcheck-agent
sudo cp env.example /etc/kowaja-healthcheck-agent/env
sudo chmod 600 /etc/kowaja-healthcheck-agent/env
sudo nano /etc/kowaja-healthcheck-agent/env   # fill in TELEGRAM_BOT_TOKEN and TELEGRAM_CHAT_ID

# Install and start the systemd service
sudo cp systemd/kowaja-healthcheck-agent.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now kowaja-healthcheck-agent
sudo systemctl status kowaja-healthcheck-agent
```

## Configuration reference

| Var | Required | Default | Notes |
|---|---|---|---|
| `TELEGRAM_BOT_TOKEN` | yes | — | from @BotFather |
| `TELEGRAM_CHAT_ID` | yes | — | from `getUpdates` |
| `HEALTH_URL` | no | `http://127.0.0.1:8000/health` | |
| `POLL_INTERVAL` | no | `1m` | Go duration syntax, e.g. `30s` |
| `FAILURE_THRESHOLD` | no | `5` | consecutive failures before DOWN |
| `HTTP_TIMEOUT` | no | `5s` | per-request timeout |

## Logs

The agent logs to stdout/stderr; under systemd, view with:

```bash
journalctl -u kowaja-healthcheck-agent -f
```
```

- [ ] **Step 4: Commit**

```bash
git add README.md systemd/kowaja-healthcheck-agent.service env.example
git commit -m "docs: add deployment guide, systemd unit, and env template"
```

---

### Task 8: Final verification

**Files:** none created — this task only runs checks across everything built in Tasks 1–7.

**Interfaces:**
- Consumes: the entire codebase from Tasks 1–7
- Produces: a verified-passing, verified-formatted, cross-compilable codebase

- [ ] **Step 1: Run the full test suite**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" test ./... -v`
Expected: PASS for every test across `config_test.go`, `checker_test.go`, `telegram_test.go`, `monitor_test.go` — no failures.

- [ ] **Step 2: Run `go vet`**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" vet ./...`
Expected: no output, exit code 0.

- [ ] **Step 3: Check formatting**

Run (PowerShell): `& "C:\Program Files\Go\bin\go.exe" fmt ./...`
Expected: no filenames printed (nothing needed reformatting). If files are printed, they were reformatted — review the diff and re-run Step 1.

- [ ] **Step 4: Verify Linux cross-compilation**

Run (PowerShell):
```powershell
$env:GOOS = "linux"
$env:GOARCH = "amd64"
& "C:\Program Files\Go\bin\go.exe" build -o kowaja-healthcheck-agent-linux .
Remove-Item Env:\GOOS, Env:\GOARCH
```
Expected: builds with no errors, produces `kowaja-healthcheck-agent-linux` (an ELF binary). Delete this file afterward — it's a verification artifact, not something to commit (already covered by `.gitignore`'s `/kowaja-healthcheck-agent` pattern; if the built name differs, remove it manually):

```powershell
Remove-Item kowaja-healthcheck-agent-linux, kowaja-healthcheck-agent.exe -ErrorAction SilentlyContinue
```

- [ ] **Step 5: Confirm working tree is clean**

Run: `git status`
Expected: `nothing to commit, working tree clean` (build artifacts from Step 4 were removed in Step 4; `.exe` from Task 6's smoke test should already be gone too — remove it now if it lingers).
