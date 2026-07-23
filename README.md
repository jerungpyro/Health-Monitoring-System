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
