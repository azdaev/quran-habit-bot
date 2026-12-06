# Backend

Schedules prayer reminders and serves the Mini App API.

```sh
go run ./cmd/main.go    # or: docker compose up backend
```

Needs PostgreSQL, Redis (`REDIS_URL`), `BOT_TOKEN`, `BOT_URL` and `OPENWEATHER_API_KEY`.

Mini App requests send `Authorization: tma <initData>`. `/internal/*` has no
auth, so keep it off the public internet.
