<p align="center">
  <img src="./docs/assets/hero.png" alt="WaMux — self-hosted WhatsApp API: WhatsApp Web and the official Cloud API behind one REST API" width="100%" />
</p>

<p align="center">
  <a href="https://github.com/FelipeEstevanatto/wamux/releases/latest"><img src="https://img.shields.io/github/v/release/FelipeEstevanatto/wamux?include_prereleases&label=version&color=00ffa7" alt="Latest version" /></a>
  <a href="https://opensource.org/licenses/Apache-2.0"><img src="https://img.shields.io/badge/License-Apache%202.0-blue.svg" alt="License: Apache 2.0" /></a>
  <a href="https://github.com/FelipeEstevanatto/wamux/pkgs/container/wamux"><img src="https://img.shields.io/badge/Container-ghcr.io-blue" alt="Container image" /></a>
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> ·
  <a href="#features">Features</a> ·
  <a href="./docs/wiki/referencia/api-reference.md">API reference</a> ·
  <a href="./docs/wiki">Documentation</a> ·
  <a href="./CHANGELOG.md">Changelog</a>
</p>

---

WaMux is a self-hosted WhatsApp API written in Go. Each **instance** is one
WhatsApp number, connected either as a linked device through
[whatsmeow](https://github.com/tulir/whatsmeow) (**WhatsApp Web**) or through
Meta's **official Cloud API**. Both are driven by the same REST API, report to
the same webhook / WebSocket / RabbitMQ / NATS events, and are managed from a
bundled React admin panel.

It ships with **no license activation, no heartbeat and no telemetry**: it starts
fully operational and never contacts a third party on its own.

| | |
|---|---|
| **Documentation** | [`docs/wiki/`](./docs/wiki): guides, API reference, deployment (in Portuguese) |
| **API reference** | [Every route](./docs/wiki/referencia/api-reference.md) · Swagger at `/swagger/index.html` |
| **Container image** | `ghcr.io/felipeestevanatto/wamux` |
| **Stack** | Go · whatsmeow · PostgreSQL · React · Docker |
| **Based on** | Forked from [Evolution Go](https://github.com/evolution-foundation/evolution-go) by Evolution Foundation (not affiliated) |
| **License** | Apache-2.0: [`LICENSE`](./LICENSE) · [`NOTICE`](./NOTICE) · [`TRADEMARKS.md`](./TRADEMARKS.md) |
| **Security** | [`SECURITY.md`](./SECURITY.md) · what changed vs. upstream: [`FORK_NOTES.md`](./FORK_NOTES.md) |

## Quick start

Requires Docker with Compose 2.24 or newer. Nothing to clone, build or configure.

```bash
mkdir wamux && cd wamux
curl -fsSL -O https://raw.githubusercontent.com/FelipeEstevanatto/wamux/main/docker/examples/docker-compose.yml
docker compose up -d
docker compose exec wamux cat /app/data/global-api-key
```

Open <http://localhost:8081/manager> and log in with that key. It is generated on
first boot and kept in the `wamux_data` volume, so back that volume up along with the
database.

| | |
|---|---|
| API | <http://localhost:8081> |
| Swagger | <http://localhost:8081/swagger/index.html> |
| Manager | <http://localhost:8081/manager> |

Then create an instance, link it to a phone and send a message (the Manager does
the same in a few clicks):

```bash
# Create an instance (global key). You choose its token: it is the instance's API key.
INSTANCE_TOKEN=$(openssl rand -hex 24)
curl -X POST http://localhost:8081/instance/create \
  -H "apikey: $GLOBAL_API_KEY" -H "Content-Type: application/json" \
  -d "{\"name\": \"sales\", \"token\": \"$INSTANCE_TOKEN\"}"

# Connect it with a webhook, then read the QR code (instance token)
curl -X POST http://localhost:8081/instance/connect -H "apikey: $INSTANCE_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"webhookUrl": "https://example.com/hook", "subscribe": ["MESSAGE", "SEND_MESSAGE"]}'
curl http://localhost:8081/instance/qr -H "apikey: $INSTANCE_TOKEN"

# Scan the QR code in WhatsApp (Settings → Linked devices), then send a message
curl -X POST http://localhost:8081/send/text -H "apikey: $INSTANCE_TOKEN" \
  -H "Content-Type: application/json" -d '{"number": "5511999999999", "text": "Hello!"}'
```

Every setting is optional. Put overrides in a `.env` next to the compose file, such as
`CLIENT_NAME`, `WAMUX_PORT`, `WAMUX_VERSION` (`latest`, a version such as `1.0.0`, or `dev`) or
`GLOBAL_API_KEY`. See [`.env.example`](./docker/examples/.env.example). Change
`POSTGRES_PASSWORD` before the first boot, if at all: the database is not published
outside Docker.

[`docker-compose.full.yml`](./docker/examples/docker-compose.full.yml) adds RabbitMQ,
NATS and MinIO, and [`docker-compose.swarm.yml`](./docker/examples/docker-compose.swarm.yml)
runs behind Traefik on Swarm.

Or with a plain `docker run` (bring your own Postgres):

```bash
docker run -d --name wamux -p 8081:8080 \
  -e POSTGRES_AUTH_DB='postgresql://user:pass@host:5432/wamux_auth?sslmode=disable' \
  -e POSTGRES_USERS_DB='postgresql://user:pass@host:5432/wamux_users?sslmode=disable' \
  -v wamux_data:/app/data \
  ghcr.io/felipeestevanatto/wamux:latest
```

## Features

**Two channels, one API**
- **WhatsApp Web** through whatsmeow: pair with a QR code, a pairing code or a
  passkey; proxy per instance; reconnects on boot.
- **Official Cloud API (WABA)**, opt-in with `CLOUD_API_ENABLED=true`: encrypted
  Meta credentials, Embedded Signup, templates, the Marketing Messages API,
  business profile and block list, BSUID identity continuity, the 24-hour window,
  per-phone rate limiting, and **coexistence** with the WhatsApp Business app
  (messages sent from the phone, history and contacts are mirrored). Groups,
  Calling and Flows are separate opt-in programs. See the
  [Cloud API guide](./docs/wiki/guias-api/api-cloud.md).
- The same `/send/*` routes work on both; a route the channel lacks answers
  `422 unsupported_on_channel` instead of failing halfway.

**Messaging**
- Text, media (streamed to disk above 64 MiB), albums, stickers, location,
  contacts, polls, calendar events, buttons, lists, carousels, products and
  catalogs; on Cloud also location requests, call buttons and address forms.
- Reactions, edits, deletes, read receipts, presence and status posts.
- `Idempotency-Key` on sends: a retried request never sends twice.

**Events**
- Per-instance webhooks with **HMAC signing** and retries, plus RabbitMQ, NATS
  (optionally JetStream) and a WebSocket stream. Subscribe by category; events
  nobody subscribed to are not even built.
- See the [events guide](./docs/wiki/recursos-avancados/events-system.md) for
  categories and real payloads.

**History and media**
- Messages persisted to Postgres and read back with keyset pagination and
  search (`/chat/history`, `/chat/chats`, `/chat/history/search`).
- Inbound media to MinIO/S3 (global or per instance) or local storage, checked
  against the sender's hash, with signed download links.

**Operations**
- Prometheus `/metrics`, `/server/health`, per-instance health and logs, an
  audit trail and a monitoring-safe fleet inventory.
- Postgres ownership leases so several WaMux servers can share one database.
- SSRF protection on every caller-supplied URL; tokens and secrets encrypted at rest.

**Manager**
- React admin panel at `/manager`: instances, QR/pairing, a messages screen with
  live updates, a live events feed, Cloud API setup, dashboard, API tester,
  in Portuguese and English. Source in [`wamux-manager/`](./wamux-manager).

**Typebot**
- Optional chatbot integration for both channels (inert until configured).

## Authentication

Two credentials, both sent in the `apikey` header:

- **Global API key** (`GLOBAL_API_KEY`): admin routes such as `/instance/create`,
  `/instance/all`, `/instance/delete/:id`, `/server/stats`, `/cloud/apps` and,
  by default, `/metrics`.
- **Instance token** (chosen when the instance is created, shown in the Manager):
  everything scoped to one instance, such as `/send/*`, `/message/*`, `/chat/*`,
  `/group/*`, `/user/*`, `/cloud/*`, `/typebot/*` and `/instance/connect`.

The [API reference](./docs/wiki/referencia/api-reference.md) lists every route
with the key it needs.

## Configuration

Create a `.env` (see [`docker/examples/.env.example`](./docker/examples/.env.example)
for the full commented list, and
[`docs/wiki/referencia/environment-variables.md`](./docs/wiki/referencia/environment-variables.md)
for the reference):

```env
SERVER_PORT=8080
CLIENT_NAME=wamux                                 # names this server; see the table below
OS_NAME=WaMux

GLOBAL_API_KEY=your-secure-api-key-here          # admin key; generated when empty

POSTGRES_AUTH_DB=postgresql://user:pass@localhost:5432/wamux_auth?sslmode=disable
POSTGRES_USERS_DB=postgresql://user:pass@localhost:5432/wamux_users?sslmode=disable
DATABASE_SAVE_MESSAGES=true                       # persist messages (feeds history + counts)
```

A few of the most-used settings:

| Variable | Description | Default |
|---|---|---|
| `GLOBAL_API_KEY` | Admin key (`/instance/all`, `/server/stats`, Manager) | generated on first boot |
| `CLIENT_NAME` | Names this server. Instances belong to it, so changing it hides them until it is changed back. Servers sharing a database need different names | `wamux` |
| `DATABASE_SAVE_MESSAGES` | Persist messages (enables history readback + dashboard counts) | `true` |
| `DATABASE_SAVE_HISTORY_SYNC` | Also store history sync batches, up to `MESSAGE_RETENTION_DAYS` old | `true` |
| `MESSAGE_RETENTION_DAYS` | Prune stored messages after N days (`0` = keep forever) | `365` |
| `CONNECT_ON_STARTUP` | Reconnect paired instances on boot | `true` (explicit API disconnects stay down) |
| `CLOUD_API_ENABLED` | Allow Cloud API (`WHATSAPP-BUSINESS`) instances | `false` |
| `SWAGGER_ENABLED` | Serve `/swagger` publicly | `true` |
| `METRICS_AUTH` | `/metrics` access: `admin`, `loopback` or `none` | `admin` |
| `WEBHOOK_HMAC_KEY` | Global key for webhook HMAC signing | none |
| `WEBHOOK_INCLUDE_TOKEN` | Include the instance token in event payloads | `true` |
| `RATE_LIMIT_PER_MINUTE` | Requests per credential / per IP (`0` disables) | `600` |
| `WEBHOOK_BASE64_MAX_BYTES` | Largest file embedded as base64 in an event; larger files stream to storage and the event carries `mediaUrl` (`0` never embeds) | `5242880` |
| `MAX_UPLOAD_BYTES` | Largest file `/send/media` accepts; files over 64 MiB stream through disk and must be a document or an MP4 video | `2147483648` |
| `MEDIA_RETENTION_DAYS` | Days to keep stored media (`0` keeps it forever) | `MESSAGE_RETENTION_DAYS` |
| `REREQUEST_FROM_PHONE` | Ask the phone to resend messages that failed to decrypt | `false` |
| `LOG_LEVEL` | Lowest level kept in the per-instance logs; `WARN` saves about a quarter of the CPU per message | `INFO` |
| `HTTP_ACCESS_LOG` | Request log: `errors`, `all` or `off` | `errors` |
| `TRUSTED_PROXIES` | Who may set `X-Forwarded-For`: IPs/CIDRs, or `none` | private addresses, so a local reverse proxy needs nothing |
| `NATS_JETSTREAM` | Publish through an existing NATS stream (at-least-once + dedupe) | `false` |

RabbitMQ, NATS, MinIO and Cloud API settings are in the same `.env.example`.

> **`/swagger` is public by default.** It is not gated by `GLOBAL_API_KEY`; set
> `SWAGGER_ENABLED=false` on an internet-facing deployment.
>
> **`/metrics` requires the global API key by default** (`METRICS_AUTH=admin`).
> Set `METRICS_AUTH=loopback` for a local scrape agent or `none` for the old
> public behaviour.

## Guides

| Topic | Where |
|---|---|
| Webhook HMAC signing, retries, dead-letter queue | [Events](./docs/wiki/recursos-avancados/events-system.md) · [Event delivery](./docs/operations/event-delivery.md) |
| Idempotent sends (`Idempotency-Key`, `/send/operations`) | [Send idempotency](./docs/operations/send-idempotency.md) |
| History pagination and search | [History pagination](./docs/operations/history-pagination.md) |
| Media storage, per-instance S3, integrity checks | [Media storage](./docs/wiki/recursos-avancados/media-storage.md) · [Media integrity](./docs/operations/media-integrity.md) |
| Metrics, health and avatar limits | [Metrics and avatars](./docs/operations/metrics-and-avatars.md) |
| Cloud API, coexistence, templates | [Cloud API](./docs/wiki/guias-api/api-cloud.md) |
| Security hardening (SSRF, secrets, proxies) | [Security](./docs/wiki/deploy-producao/security.md) |

## Build from source

```bash
git clone https://github.com/FelipeEstevanatto/wamux.git
cd wamux
docker build -t ghcr.io/felipeestevanatto/wamux:local .
WAMUX_VERSION=local docker compose -f docker/examples/docker-compose.yml up -d
```

> Building the image requires **BuildKit** (Docker Engine 23+ or Docker Desktop,
> the default on current releases). It uses Go build-cache mounts, so a source
> change rebuilds in seconds.

### Local development (no Docker for the app)

```bash
make setup                    # installs deps + prepares .env
# edit .env: POSTGRES_* pointing at a reachable Postgres
make dev
```

`make help` lists every target. `make test`, `make test-manager` and `make lint`
run the checks CI runs; `make smoke` builds the image and boots it against
Postgres. To build the manager alone: `make manager-install && make manager-build`.
[`AGENTS.md`](./AGENTS.md) has the codebase map and the rules for changes.

### Releasing

`VERSION` is the source of truth. A merge to `main` publishes the immutable
`<version>` and `sha-<short>` tags and creates a GitHub **pre-release**; it does
**not** move `latest`. After the pre-release has been checked, run
**Actions → Promote release** with its version. That points `latest` and
`<major>.<minor>` at the same image digest, with no rebuild, and marks the
release as latest. The publish job fails instead of overwriting an existing tag.

## Documentation

The full manual lives in [`docs/wiki/`](./docs/wiki):

| Start here | Concepts | API | Operations |
|---|---|---|---|
| [Introduction](./docs/wiki/fundamentos/introduction.md) | [Architecture](./docs/wiki/conceitos-core/architecture.md) | [API overview](./docs/wiki/guias-api/api-overview.md) | [Docker deploy](./docs/wiki/deploy-producao/docker-deployment.md) |
| [Installation](./docs/wiki/fundamentos/installation.md) | [Instances](./docs/wiki/conceitos-core/instances.md) | [API reference](./docs/wiki/referencia/api-reference.md) | [Security](./docs/wiki/deploy-producao/security.md) |
| [Quickstart](./docs/wiki/fundamentos/quickstart.md) | [Events](./docs/wiki/recursos-avancados/events-system.md) | [Environment variables](./docs/wiki/referencia/environment-variables.md) | [Debugging](./docs/wiki/desenvolvimento/debugging.md) |

## Project layout

```
wamux/
├── cmd/wamux/             # Application entry point
├── pkg/                   # Go packages (routes, services, whatsmeow, cloud, ...)
├── wamux-manager/         # Manager SPA source (React/Vite)
├── manager/dist/          # Built manager assets served at /manager
├── docker/examples/       # Ready-to-run compose files
├── docs/wiki/             # Documentation
├── docs/                  # Generated Swagger, operations notes, README assets
├── benchmarks/            # Performance scenarios and baselines
├── .github/workflows/     # GHCR publish, image scan, security scans
├── Dockerfile
├── Makefile
└── VERSION                # Single source of truth for the version
```

## Contributing

Issues and pull requests are welcome in this repository.

- Do **not** open a public issue for security problems; see [`SECURITY.md`](./SECURITY.md).
- Development setup and conventions: [`AGENTS.md`](./AGENTS.md),
  [`docs/wiki/desenvolvimento/development-guide.md`](./docs/wiki/desenvolvimento/development-guide.md)
  and [`docs/wiki/desenvolvimento/contributing.md`](./docs/wiki/desenvolvimento/contributing.md).

## License & attribution

Apache License 2.0, with the additional conditions in [`LICENSE`](./LICENSE)
(see also [`NOTICE`](./NOTICE) and [`TRADEMARKS.md`](./TRADEMARKS.md)). The code
was originally forked from
[Evolution Go](https://github.com/evolution-foundation/evolution-go) by Evolution
Foundation; its copyright and trademark notices are retained. WaMux is not
affiliated with, endorsed by, or an official release of Evolution Foundation, and
`LICENSE` condition **1.b** requires any system that uses it to surface a clear,
administrator-visible notice (the Manager's **Sobre / About** page satisfies it).
