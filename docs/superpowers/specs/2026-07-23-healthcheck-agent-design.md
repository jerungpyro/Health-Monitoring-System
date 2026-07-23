# KOWAJA Health-Check Agent — Design

## Summary

A small Go binary that runs on the KOWAJA backend's VM as a host systemd service. It polls
the backend's `/health` endpoint over `localhost` once a minute, tracks UP/DOWN state with a
debounce, and sends a Telegram message on each `up → down` and `down → up` transition. It
makes only outbound calls (localhost HTTP + HTTPS to `api.telegram.org`), so it works
regardless of the VM's inbound-firewall block.

Source context for the system being observed: `healthcheck-agent-context.md` (KOWAJA
repository state as of 2026-07-23).

## Goals

- Detect when the KOWAJA backend process goes down or comes back up, and alert via Telegram.
- Run unattended as a systemd service, surviving reboots and its own crashes.
- Be simple enough that a single engineer can read, build, and deploy it in one sitting.

## Non-goals (explicitly out of scope for v1)

- Readiness/DB-health checking — `/health` is liveness-only by design decision; do not add a
  DB-backed probe.
- A second alert channel (e.g. email) if Telegram is unreachable — Telegram-only for v1.
- Containerized deployment — host systemd service only (see Decisions).
- Config file support — environment variables only.
- CI/release automation — manual cross-compile + deploy for v1.

## Decisions carried in from the context doc

- **Liveness-only.** Poll `GET /health`; `200` + `{"status":"ok"}` = healthy. No DB probe.
- **Poll interval: 1 minute.**
- **Debounce: 5 consecutive failed polls** before declaring `DOWN` and alerting (~5 min
  detection latency). Recovery alert fires on the first non-failure poll after `DOWN`.
- **`429` = alive-but-rate-limited**, not a failure — doesn't count toward the debounce.

## Decisions made during this brainstorm

- **Deployment target: host systemd service**, not a sibling Docker container. Reaches the
  backend at `http://127.0.0.1:8000/health`.
- **Credentials: environment variables**, via a systemd `EnvironmentFile` (`chmod 600`), not a
  config file. `TELEGRAM_BOT_TOKEN` and `TELEGRAM_CHAT_ID` are required with no defaults.
- **No fallback alert channel.** Telegram-only. If Telegram delivery ultimately fails after
  retries, log and move on.
- **No CI/build automation for v1.** README documents manual cross-compilation
  (`GOOS=linux GOARCH=amd64 go build`) and manual install.
- **Outbound HTTPS egress to `api.telegram.org` is not yet verified** by the user — this is a
  deployment-time risk to check early, not a build-time blocker.
- **Code structure: single package, split into files by concern** (no `internal/`/`cmd/`
  layout) — sized to a ~4-responsibility single-binary tool while keeping the state machine
  and Telegram client independently unit-testable.

## Architecture

One Go package, five source files:

| File | Responsibility |
|---|---|
| `main.go` | Entrypoint: load config, wire up components, run the poll loop, handle `SIGTERM`/`SIGINT` for graceful shutdown |
| `config.go` | Read + validate env vars; fail fast (log + non-zero exit) on missing required values |
| `checker.go` | One HTTP GET to `/health`; classify the result |
| `monitor.go` | State machine: debounce, transition detection, duration tracking |
| `telegram.go` | Format + send alert messages via the Telegram Bot API, with bounded retry |

### Data flow

```
main → config.Load() → checker.New(url, timeout) → telegram.New(token, chatID)
     → monitor.New(checker, notifier, threshold) → loop: every pollInterval, monitor.Tick()
```

Each `Tick()`: poll → classify → update state → if state changed, format message → send
(with retry) → log outcome. A single poll or send failure never terminates the process.

### Result classification (`checker.go`)

- HTTP `200` with body `{"status":"ok"}` → **Success**
- HTTP `429` → **RateLimited** — proves the process is alive; treated like Success for state
  purposes, logged distinctly
- Connection refused, timeout, or any other status (including 5xx) → **Failure**

### State machine (`monitor.go`)

- States: `Unknown` (at startup) → `Up` / `Down`.
- On startup, the first poll establishes a baseline silently — no alert fires just because the
  agent started while the backend was already healthy.
- `Failure` increments a consecutive-failure counter. At `FAILURE_THRESHOLD` (default 5),
  state → `Down`; alert sent; `downSince` timestamp recorded.
- `Success` or `RateLimited` before the threshold resets the counter; no alert.
- The first `Success`/`RateLimited` while `Down` → state → `Up`; recovery alert sent,
  including the outage duration (`now - downSince`).

### Config (`config.go`) — environment variables only

| Var | Required | Default |
|---|---|---|
| `TELEGRAM_BOT_TOKEN` | yes | — |
| `TELEGRAM_CHAT_ID` | yes | — |
| `HEALTH_URL` | no | `http://127.0.0.1:8000/health` |
| `POLL_INTERVAL` | no | `1m` |
| `FAILURE_THRESHOLD` | no | `5` |
| `HTTP_TIMEOUT` | no | `5s` |

Missing/invalid required values → log a clear error and exit non-zero at startup.

### Error handling

- Poll failures: logged at the point of occurrence; loop continues.
- Telegram send failures: retried with exponential backoff, capped (e.g. 5 attempts over
  roughly a minute) so a stuck send can't block polling indefinitely. If all retries are
  exhausted, log an error and continue — no fallback channel, per the decision above.
- Startup config errors: log and exit non-zero. The systemd unit's `RestartSec` is set high
  enough to avoid a tight crash loop on persistent misconfiguration.

## Testing strategy

- `monitor_test.go` — table-driven tests feeding sequences of Success/Failure/RateLimited
  results into the state machine via a fake checker, asserting exactly when transitions and
  alerts fire (debounce threshold, counter reset, recovery, startup baseline) using a fake
  notifier that records calls. No network involved.
- `telegram_test.go` — `httptest.Server` standing in for the Telegram Bot API: verifies
  message content/formatting, retry-then-succeed behavior, and give-up-after-max-attempts.
- `checker_test.go` — `httptest.Server` returning `200`/`429`/`500`/a hang (timeout) to verify
  classification logic.
- No integration test against a real KOWAJA backend — not available in this environment.

## Deployment artifacts

- `README.md` — build instructions, a Telegram bot setup walkthrough (via @BotFather and
  obtaining a `chat_id`), install steps, and a reminder to verify outbound HTTPS to
  `api.telegram.org` from the VM before relying on alerts.
- `systemd/kowaja-healthcheck-agent.service` — unit file with `Restart=always`, a
  non-trivial `RestartSec`, and `EnvironmentFile=/etc/kowaja-healthcheck-agent/env`.
- `env.example` — template for the `EnvironmentFile` (token, chat ID, optional overrides).

## Repo layout

```
go.mod                          (module kowaja-healthcheck-agent)
main.go / main_test.go (if any)
config.go / config_test.go
checker.go / checker_test.go
monitor.go / monitor_test.go
telegram.go / telegram_test.go
README.md
systemd/kowaja-healthcheck-agent.service
env.example
.gitignore
```

## Open risk (not a blocker)

Outbound HTTPS egress to `api.telegram.org:443` from the VM has not yet been verified by the
user. If egress is restricted, Telegram delivery will silently fail (logged, retried, then
dropped per the error-handling design above). Recommend verifying this early during
deployment, independent of the build.
