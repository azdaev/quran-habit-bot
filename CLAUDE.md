# Quran Habit Bot

> Telegram-бот для формирования привычки ежедневного чтения Корана.
> Трекинг прогресса, напоминания во время молитв, веб-интерфейс для настроек.

## Tech Stack

| Layer | Tech |
|-------|------|
| Bot Service | Go 1.25, telegram-bot-api/v5, pgx/v5, Logrus |
| Backend API | Go 1.25, Gin, pgx/v5, Redis, Producer/Consumer tasks (rolling scheduling) |
| Frontend | SvelteKit 2, TypeScript 5, Vite 7, adapter-static |
| Database | PostgreSQL 18 in prod (verified 18.3); dev compose and integration tests still run 15-alpine |
| Cache | Redis (prayer times); `cities` table is the geocoding store |
| Migrations | Goose (in `bot/migrations/`) |
| Monitoring | Grafana + PostgreSQL datasource |
| Infra | Docker Compose, GitHub Actions (deploy to VPS) |

## Project Structure

```
quran-habit-bot/
├── readingday/                   # SHARED Go module: local-day reading facts
│   ├── go.mod                    # streaks, today/week totals, repairs
│   └── store.go                  # imported by BOTH bot and backend via replace
│
├── bot/                          # Telegram Bot Service
│   ├── cmd/main.go
│   ├── internal/
│   │   ├── clients/
│   │   │   ├── backend/          # HTTP client to Backend API
│   │   │   └── geocoding/        # OpenWeather geocoding (via backend proxy)
│   │   ├── model/                # Data models
│   │   ├── repository/           # DB access layer
│   │   ├── service/
│   │   │   ├── broadcast/        # Broadcast service (segment queries + task creation)
│   │   │   ├── localization/     # i18n (RU, EN)
│   │   │   ├── onboarding/       # New user flow
│   │   │   ├── prayer/           # City validation (geocoding only)
│   │   │   ├── reading/          # Reading tracker
│   │   │   ├── stats/            # Statistics
│   │   │   └── user/             # User management
│   │   └── transport/            # Telegram handlers
│   │       ├── handler.go        # Main handler setup
│   │       ├── router.go         # Command routing
│   │       ├── messages.go       # Message handlers
│   │       ├── callbacks.go      # Callback query handlers
│   │       ├── read.go           # Reading confirmation flow
│   │       ├── stats.go          # /stats command
│   │       ├── onboarding.go     # New user onboarding
│   │       ├── broadcast.go      # /broadcast admin command
│   │       ├── ramadan.go        # Ramadan broadcast commands
│   │       ├── reengagement.go   # Re-engagement messages
│   │       └── weekly_summary.go # Weekly summary logic
│   ├── migrations/               # Goose SQL migrations
│   ├── assets/                   # Static files
│   └── Dockerfile
│
├── backend/                      # Backend API Service
│   ├── cmd/main.go               # Entry: starts Gin, Producer, Consumer, Snapshots
│   ├── internal/
│   │   ├── handlers/             # Gin route handlers
│   │   ├── middleware/           # Auth (Telegram initData) & CORS
│   │   ├── consumer/             # Task consumer (rolling scheduling + broadcast delivery)
│   │   ├── producer/             # Task scheduler (creates today's prayer tasks)
│   │   ├── prayercache/          # Redis-backed prayer times cache
│   │   ├── snapshots/            # Daily analytics snapshots (03:00 UTC cron)
│   │   ├── models/               # Data structures
│   │   ├── services/             # Business logic
│   │   ├── database/             # DB connection pool
│   │   ├── clients/              # External API clients (geocoding)
│   │   └── redis/                # Redis client
│   └── Dockerfile
│
├── frontend/                     # SvelteKit WebApp (Telegram WebApp)
│   ├── src/
│   │   ├── routes/              # +page.svelte, +layout.svelte
│   │   ├── lib/
│   │   │   ├── components/      # UI components
│   │   │   ├── stores/          # Svelte stores
│   │   │   ├── services/        # API clients
│   │   │   └── i18n/            # Translations
│   │   └── app.css
│   └── Dockerfile
│
├── grafana/                      # Monitoring dashboards
│   ├── dashboards/              # Dashboard JSON exports
│   │   ├── quran-habit-analytics.json  # Main analytics dashboard
│   │   ├── technical.json              # Technical/infrastructure dashboard
│   │   ├── north-star-metrics.json
│   │   └── levels-analytics.json
│   └── provisioning/            # Grafana provisioning config
│       ├── dashboards/
│       └── datasources/
│
├── scripts/                      # Utility scripts (cities seed, log parser)
├── docker-compose.yml            # Dev environment
├── docker-compose.prod.yml       # Production
└── Makefile                      # Build automation
```

## Database Schema

Key tables (all migrations in `bot/migrations/`):

| Table | Purpose |
|-------|---------|
| `users` | User profiles: city, language, pages_per_prayer, last_page, is_active, enabled_prayers_mask, blocked_at, theme ('auto'/'light'/'dark'), last_reengagement_at, khatm_count, pages_this_circle |
| `cities` | Canonical city → coords (`name_normalized` PK, lat, lng, geocoded_at). Single source of truth for geocoded coordinates |
| `user_confirmed_read` | Reading confirmations with pages_read, read_at |
| `streak_repairs` | Days paid back by reading double the next day (када). Unioned into every streak query |
| `prayer_tasks` | Scheduled prayer reminder tasks (producer/consumer, rolling scheduling) |
| `broadcast_tasks` | Queued broadcast messages per user (status: pending/completed/failed/cancelled) |
| `mushaf_file_ids` | Telegram file_id cache for mushaf page images. Pages are sent as **photos**: `photo_file_id` / `photo_file_id_dark`. `file_id` / `file_id_dark` hold the old document uploads and are only a delivery fallback for a page whose photo is not seeded. Fill with `./main seed-mushaf --dir assets/mushaf_pages [--dark]` from a checkout (the PNGs are not in the image) |
| `daily_snapshots` | Point-in-time analytics snapshots (blocked_users, streak_7plus) |

### Streak & Khatm Semantics

Two mechanics change what a "day" and a "khatm" mean, both enforced in SQL:

- **Khatm** = a pass through the mushaf that wrapped past page 604 with at least
  604 confirmed pages read inside it. `users.pages_this_circle` accumulates since
  the last wrap; `users.khatm_count` increments only on a qualifying wrap. Position,
  accumulator and counter move in one `UPDATE ... FOR UPDATE`
  (`repository.IncrementLastPageBy`), so a double tap cannot award two.
  Editing `last_page` from the WebApp moves position without touching the
  accumulator — the counter cannot be self-assigned.
- **Када (streak repair)** = a missed day paid back by reading twice the daily norm
  the next day. Offered only when the user missed *exactly* yesterday off a streak
  of ≥3, and at most once per 7 days. The repair is earned by the deed, not by
  accepting an offer, so no acceptance state is stored anywhere. Repaired dates are
  `UNION`ed into `reading_dates` in `CurrentStreak`, `LongestStreak` and
  `CountStreakUsers` — pages stay recorded on the day they were actually read.

### Analytics Design

Two categories of metrics:

- **Derivable** (computed on-the-fly from existing data): DAU, WAU, pages/day, pages/week, new users, per-user streaks — all from `user_confirmed_read` and `users.created_at`; streak endpoint in `backend/internal/handlers/streak.go` uses pure SQL, no separate table
- **Snapshot-only** (mutable state needs point-in-time capture): `blocked_users`, `streak_7plus` — stored in `daily_snapshots` by cron at 03:00 UTC

At current scale (~7K users, ~40K reads), on-the-fly aggregation takes <100ms.

## API Endpoints (Backend)

```
GET  /health                           # Readiness: PostgreSQL and Redis (503 if unavailable)
GET  /live                             # HTTP liveness
GET  /api/v1/user/settings             # Get user settings
GET  /api/v1/user/streak               # Get user streak stats
PUT  /api/v1/user/city                 # Update city
PUT  /api/v1/user/language             # Update language
PUT  /api/v1/user/pages-per-prayer     # Update pages per prayer
PUT  /api/v1/user/active               # Toggle notifications
PUT  /api/v1/user/last-page            # Update current page
PUT  /api/v1/user/enabled-prayers      # Update enabled prayers
PUT  /api/v1/user/theme                # Update mushaf theme (auto/light/dark)
POST /internal/v1/tasks/create-today   # Create prayer tasks (internal)
GET  /internal/v1/geocoding            # Get coordinates for city (internal)

# Bot API (served by bot on port 8080)
GET  /health                           # Readiness: PostgreSQL (503 if unavailable)
GET  /live                             # HTTP liveness
POST /api/notify                       # Trigger prayer notification for user
POST /api/broadcast-send               # Send single broadcast message to user
```

Auth: Telegram WebApp initData validation (public endpoints). No auth on internal endpoints (network-isolated).
Public Caddy rejects `/internal` and `/internal/*`; bot calls the backend using
`http://backend:8080` on the Compose network.

## Bot Commands

Registered in the Telegram menu (`setupBotCommands` in `transport/handler.go`):

| Command | Description |
|---------|-------------|
| `/start` | Start bot / registration |
| `/read` | Get next pages |
| `/stats` | Show reading statistics |

Also routed but not in the menu (admin / internal):

| Command | Description |
|---------|-------------|
| `/scheduletasks` | Admin: trigger backend `CreateTodayTasks` |
| `/broadcast` | Admin: send message to user segments |
| `/ramadan_start` | Admin: broadcast Ramadan mode start |
| `/ramadan_end` | Admin: broadcast Ramadan mode end |
| `/richpreview` | Admin: send the 3 Rich Message variants (multi-page prompt, weekly summary, re-engagement) to yourself, ignoring `RICH_MESSAGES`. Buttons are live |

Settings WebApp is the `⚙️ Настройки` button of the one reply keyboard
(`createMainKeyboard`, a `KeyboardButton.web_app` pointing at `MINIAPP_URL`).
The keyboard arrives with `/start` and with the onboarding completion message,
so no message needs an inline URL button for it — there is no `/settings` command.

### Rich Messages (Bot API 10.1)

`RICH_MESSAGES` switches four messages to `sendRichMessage` (html form, see
`transport/rich.go`): the multi-page reading prompt (context + pages + question
+ buttons in one message; two or more pages go inside a `<tg-slideshow>`, so a
10-page prayer is one swipeable block instead of 10 stacked images), `/stats`
(`<h3>` + the heatmap + `<table compact>`), the weekly summary (`<h3>` +
`<table compact>`), and the re-engagement hadith (`<aside>` pull quote). Every
rich send falls back to the plain variant on an API error.
`telegram-bot-api v5.5.1` knows nothing about rich messages, so the request is
built by hand and goes through `bot.MakeRequest` — or `bot.UploadFiles` for
`/stats`, whose heatmap is generated per request and has no file_id, so it
rides along as `attach://heatmap` (`sendRichUpload`). Buttons on a rich prompt carry
the `rich_` callback prefix, because clearing them works differently from a text
message. On by default; set `RICH_MESSAGES=0` to fall back to plain messages.
`/richpreview` shows the prompt, summary and hadith variants on a real client
at any time; `/stats` is rich on its own.

## Onboarding

New users see this flow on first `/start`:

1. **Language picker** (mixed-language inline buttons): RU / EN / UZ.
2. **Intro + city picker**: the language message is *edited in place* into the
   intro ("📖 This bot reminds you to read the Quran after prayer. We'll start
   small: 1 page after Maghrib. You can choose more in settings.") plus the city
   question, with 5 preset cities + "Other" (free-text + geocoding fallback).
   If the edit fails, the same content is sent as a new message.
3. **Starting page**: free text 1–604, or the inline button "С начала" (`onboard_page_1`).
4. **Completion** carrying the main reply keyboard (Read / Stats / Settings).
5. **First reading task** fires immediately (mushaf page + confirmation buttons).

State machine lives in `bot/internal/service/onboarding/` (in-memory; bot restart drops in-flight state — user just retries `/start`).

### New user defaults

Set by `repository.CompleteOnboarding`:

- `pages_per_prayer = 1` (DB column default — not overridden by code)
- `enabled_prayers_mask = PrayerMaskMaghrib` (8 — Maghrib only)
- `is_active = true`
- `language`, `city`, `last_page` from onboarding answers

Rationale: data showed the historical "all 5 prayers + 2 pages" cohort blocked at ~73% within 30–90 days. Starting users at 1 page/day after Maghrib gives the habit a chance to stick before they escalate via the WebApp. `PrayerMaskDaytime` (Dhuhr+Asr+Maghrib) is no longer the new-user default but is still used for `ResetUserSettings` flows.

## Key Constants

- **Quran pages**: 604 (Madani Mushaf)
- **Juz**: 30, **Surahs**: 114
- **Prayers**: Fajr, Dhuhr, Asr, Maghrib, Isha
- **Pages per prayer**: 1-30 (configurable; DB default 1)
- **Languages**: RU, EN, UZ

## Prayer Task Creation Flow

The producer (`backend/internal/producer/producer.go`) creates prayer reminder tasks:

1. Runs at midnight UTC (daily ticker) + startup catchup (idempotent via `ON CONFLICT DO NOTHING`)
2. Groups all active, non-blocked users by city (filtered in SQL: `is_active = TRUE AND blocked_at IS NULL`)
3. For each city: resolves coordinates through `GeocodingService` (cities table → OpenWeather on miss) → fetches prayer times (Redis-cached per date+coords, with static fallback if API unavailable)
4. For each user in city: creates tasks for enabled prayers that haven't passed yet
5. Tasks inserted in batches of 500 via `pgx.Batch`

### Rolling Scheduling

After the consumer sends a prayer notification, it immediately schedules the **next prayer task** for that user (rolling forward). This means tasks are created continuously, not just once at midnight.

- Coordinates live in the `cities` table keyed by `LOWER(TRIM(city))`; `users` stores only the city string
- `GeocodingService` (`backend/internal/services/geocoding.go`) is the single entry point for city → coords: reads from `cities`, falls back to OpenWeather on miss, and upserts the result so subsequent lookups hit the table
- Prayer cache backed by Redis (`prayercache` package), keyed by `prayer_times:{lat}:{lng}:{year}:{month}`
- Monthly data fetched once from Aladhan API, then served from Redis for ~2 months (TTL 62 days)

### Producer Resilience

- **Startup catchup**: `CreateTodayTasks` runs immediately on `Start()`. If the service restarts after midnight, tasks are created on startup.
- **Midnight ticker**: Daily ticker at 00:00:10 UTC recreates all tasks from scratch, preventing permanent chain-breaks from rolling scheduling failures.
- **Retry logic**: Failed cities get 3 attempts with 5s delays per city. If cities still fail, exponential backoff retries (2m, 5m, 10m, 15m... up to 10 rounds) run in the background. Stops on context cancellation or day change.
- **Fallback prayer times**: When Aladhan API and Redis are both unavailable, static approximate times are used (Fajr 04:00, Dhuhr 12:00, Asr 15:00, Maghrib 18:00, Isha 20:00 local).
- **Graceful shutdown**: SIGTERM/SIGINT cancel the root context, propagating to producer, consumer, and snapshot goroutines.
- **Context cancellation**: Retry sleeps use `select` on `ctx.Done()` — shutdown is not blocked.
- **Observability**: Logs city/user counts, per-city failures. Grafana alert fires via Telegram when tasks < 1000.

### Concurrency & Safety

- **Broadcast sessions**: Protected by `sync.RWMutex` (`broadcastMu` in `handler.go`). All map access must go through lock.
- **Context propagation**: All HTTP handlers use `r.Context()` or thread `ctx` from callers. Never use `context.Background()` in request handlers.
- **Goroutine lifecycle**: Background goroutines (prefetch, warmup) must use `context.WithTimeout(context.Background(), ...)` — not the parent request context.
- **HTTP response bodies**: Always `defer resp.Body.Close()` after nil check to prevent leaks on redirect errors.

### Prayer Times Cache (`backend/internal/prayercache/`)

- Two-tier: Redis → Aladhan API (`/v1/calendar` monthly endpoint, method=2 MWL)
- Redis keyed by `"prayer_times:{lat:.4f}:{lng:.4f}:{year}:{month}"`, TTL 62 days (~2 months)
- Fetches entire month at once, caches all days; one API call per (location, month) then served from Redis
- Fallback static prayer times when API + Redis both fail (approximate local times)
- Warmup on startup: synchronous, current month only, 10 concurrent goroutines, 3-minute timeout
- Prefetch next month when day >= 25 (triggered by consumer after each completed task)
- **Single source of truth**: bot does NOT call Aladhan directly — only the backend's prayercache does

### Monitoring

- Grafana alerts configured in `grafana/provisioning/alerting/`
- Telegram notifications via `BOT_TOKEN` and `ALERT_CHAT_ID` env vars
- Alert rules: tasks < 1000 (anomaly low), tasks = 0 (complete failure)

## Broadcast Feature (`/broadcast`)

Admin-only command. Flow:

1. Admin sends `/broadcast`
2. Selects segment: All / Without city / Inactive 30+ days
3. Enters message text
4. Confirms — records inserted into `broadcast_tasks` with status `pending`
5. Backend consumer picks up tasks (30 msg/sec rate limit), POSTs to bot `/api/broadcast-send`
6. Bot sends message via Telegram API, status updated to `completed` or `failed` (max 3 attempts)

### Broadcast Segments

| Segment | Filter |
|---------|--------|
| All | `blocked_at IS NULL AND is_active = TRUE` |
| Without city | `blocked_at IS NULL AND is_active = TRUE AND (city IS NULL OR city = '')` |
| Inactive 30d | `blocked_at IS NULL AND is_active = TRUE`, has ≥1 read, no reads in last 30 days |

### Admin Configuration

```
ADMIN_USER_IDS=123,456,789   # comma-separated (priority)
ADMIN_USER_ID=123            # fallback for single admin
```

Loaded at startup — requires redeploy to change.

## External APIs

- **OpenWeather Geocoding**: `api.openweathermap.org/geo/1.0/direct` — city coordinates (called by backend only)
- **Aladhan Prayer Times**: `api.aladhan.com/v1/calendar` — monthly prayer schedule, method=2 MWL (called by backend's prayercache only)
- **Telegram Bot API**: messages, callbacks, WebApp

## Environment Variables

### Bot
```
BOT_TOKEN
PG_HOST, PG_PORT, PG_DB_NAME, PG_USER, PG_PASSWORD
BACKEND_URL
MINIAPP_URL               # direct https URL of the settings Mini App (required; prod compose defaults it to https://app.$DOMAIN); NOT the t.me deep link
RICH_MESSAGES             # 0 = disable Rich Messages; default on
API_PORT                  # default 8080
ADMIN_USER_IDS            # comma-separated admin Telegram IDs
ADMIN_USER_ID             # fallback single admin ID
HTTPS_PROXY               # optional proxy for Telegram API; set it where Telegram is blocked
BOT_API_BASE              # optional custom Telegram API base (for local testing with tgmock)
```

### Backend
```
PG_HOST, PG_PORT, PG_DB_NAME, PG_USER, PG_PASSWORD
BOT_TOKEN
BOT_URL                   # bot API base URL (e.g. http://bot:8080)
PORT                      # default 8080
REDIS_URL                 # Redis connection string (required)
OPENWEATHER_API_KEY
```

### Frontend
```
VITE_API_URL              # required for production builds, e.g. https://api.example.com
```

## Development

```bash
docker-compose up -d                              # Dev
docker-compose -f docker-compose.prod.yml up -d   # Prod

make build          # Build all
make test           # Run tests
make lint           # golangci-lint

# Migrations
cd bot && goose -dir migrations postgres "$CONNECTION_STRING" up
# If gaps exist (missing migrations before current version):
cd bot && goose -dir migrations postgres "$CONNECTION_STRING" up --allow-missing
```

### Local Testing with tgmock

```bash
BOT_API_BASE=http://localhost:3000  # route bot to mock Telegram API
```

Uses `tgmock` MCP tool. Bot must be started with `BOT_API_BASE` pointing to mock server.

## Deployment

- **Production**: GitHub Actions (`.github/workflows/deploy.yml`), auto-deploy on
  push to `main`. Builds bot/backend/frontend images, pushes to GHCR, then SSHes
  into the VPS and runs `docker compose -f docker-compose.prod.yml`: pull → bring
  up `db` → run the one-shot `migrate` service → `up -d --remove-orphans` →
  recreate `caddy`. Migrations run automatically every deploy — no manual goose
  step needed on the normal path. The deploy also writes the deployed SHA into
  `IMAGE_TAG` in the server's `.env`, so a manual `docker compose up` starts the
  same build.
- **Prod host**: one VPS (the `VPS_HOST` repo secret) with the Compose stack.
  The host must reach Telegram, Aladhan and OpenWeather; where Telegram is
  blocked, set `HTTPS_PROXY`. The live stack is the `quran-habit-*` containers
  on the `quran-habit-bot_quran-habit-network` compose network; the live DB
  container is `quran-habit-postgres`.
- **Domains**: set the `DOMAIN` repo variable in GitHub Actions. CI bakes
  `VITE_API_URL=https://api.$DOMAIN` into the frontend, and the deploy writes
  `DOMAIN` into the server `.env` (Caddy serves `app.`, `api.`, `metrics.` on it).
- **Build context is the repository root** for bot and backend: both link the
  shared `readingday/` module through `replace => ../readingday`, which is
  unreachable from a context scoped to the service folder. `docker-compose.prod.yml`
  and `deploy.yml` both use `context: .` with `dockerfile:`/`file:` pointing at
  the repo root. `frontend` still builds from `./frontend`.
- **Verify images before touching deploy config**: `make images`. Host-side
  `go build`, `go test` and CI all pass even when no image can be built; this blind spot once
  kept both services undeployed.
- **Monitoring**: Grafana at `metrics.$DOMAIN`, served by the `quran-habit-grafana` container.
- **Backups**: Daily encrypted PostgreSQL dumps go to the `ALERT_CHAT_ID` admin chat
  and `/var/backups/quran-habit`. The VPS stores only the public age recipient;
  the secret recovery key stays offline with the owner. See `scripts/README.md` for
  timer management, key storage and a restore procedure. Deployment waits for
  bot/backend dependency healthchecks.
- **Branch strategy**: `main` = production, `stage` = staging, `feature/*` / `claude/*` = feature branches

### Post-deploy Checklist (manual fallback only)

Migrations run automatically as part of the GH Actions `deploy` job (the
`migrate` one-shot service in `docker-compose.prod.yml`). Only do this by hand
if that step failed, or you're patching prod directly between deploys:

```bash
ssh root@<vps-host> 'docker exec quran-habit-bot sh -c "goose -dir /app/migrations postgres \"postgres://\$PG_USER:\$PG_PASSWORD@db:\$PG_PORT/\$PG_DB_NAME?sslmode=disable\" up --allow-missing"'
```

The `sh -c` layer matters: `docker exec` execs argv directly with no shell, so a
bare `$PG_USER` in the command never expands — it has to be handed to a shell
*inside* the container that inherits its env. Verified live against prod
2026-07-27 (idempotent — `goose ... up` is a no-op when already current).

Caveat: the innermost `"postgres://..."` is still a real double-quoted string
evaluated by the container's shell, so `$(...)`/backtick command substitution
inside it would execute. Not exploitable today since `PG_USER`/`PG_PASSWORD`
aren't attacker-controlled, but if a future password rotation ever generates a
value containing `$(` or a backtick, this exact command becomes shell
injection inside the container. Don't paste a rotated credential into this
command without checking it first.

`db` resolves to `quran-habit-postgres` on the compose network — the actual live
DB. Credentials live in `/opt/quran-habit-bot/.env` on the VPS.

## Grafana Dashboards

Dashboard JSON files stored in `grafana/dashboards/`. Main dashboard (`quran-habit-analytics.json`) includes:

**Real-time panels**: DAU, new users/day, pages/day, cumulative user growth, streak distribution, reading progress funnel, churn analysis, reading frequency pie, New vs Blocked trend, stat cards (total/active/blocked/completed users, 7-day DAU/pages/new users/avg pages)

**Historical panels** (weekly aggregation): Pages/week bars, WAU/week bars, new users/week bars, pages per active user/week line, DAU/MAU stickiness ratio, blocked users trend, streak 7+ trend

**Block structure panels**: time-to-block histogram, block rate by `pages_per_prayer`, block rate by language, block rate by number of enabled prayers — all on the `users.blocked_at` timestamp.

**Technical dashboard** (`technical.json`): Infrastructure and performance metrics

### blocked_at backfill caveat

`users.blocked_at` was added in `20260305120000_add_blocked_at_column.sql` and backfilled in two batches: 3899 rows stamped `2026-03-01` and 815 rows stamped `2026-04-13`. Anything that breaks down blocks by day (panels 151/152/153/302/307/308/309/310) filters with `blocked_at >= '2026-04-14'` to exclude these synthetic dates. Cumulative counts (panel 11, panel 306) are unfiltered since the backfill captures real blocks just with imprecise timestamps.
