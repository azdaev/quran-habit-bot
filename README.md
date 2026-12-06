# Tilawa

A Telegram bot that helps you read the Quran every day. Formerly Quran Habit Bot.
Try it: [@quran_habit_bot](https://t.me/quran_habit_bot).

After the prayers you pick, it sends the next page of the mushaf and asks if
you read it. Start with one page after Maghrib, grow from there. It counts your
streak and your khatms, and settings live in a small Telegram Mini App.

Works in Russian, English and Uzbek.

## Run it

You need Docker, a bot token from [@BotFather](https://t.me/BotFather) and a free
[OpenWeather](https://openweathermap.org/api/geocoding-api) key to find cities.

```sh
cp .env.bot.example .env.bot            # add your token and key
cp .env.backend.example .env.backend
docker compose up -d db redis
cd bot && goose -dir migrations postgres "postgres://quran_bot:your_secure_password@localhost:5432/quran_bot_db?sslmode=disable" up
cd .. && docker compose up -d
```

Then send `/start` to your bot.

## Inside

- `bot/` — the Telegram bot (Go)
- `backend/` — reminders by prayer time and the Mini App API (Go, Redis)
- `frontend/` — the settings Mini App (SvelteKit)
- `grafana/` — dashboards

Prayer times come from [Aladhan](https://aladhan.com/prayer-times-api).
To host it yourself, see `docker-compose.prod.yml` and `.env.deploy.example`.

## Thanks

- [@aabbuukkaarr8](https://github.com/aabbuukkaarr8) built broadcasts and the first deploy pipeline.

## Contributing

Pull requests are welcome. Three rules:

- Explain what you changed and why.
- If the UI or UX changes, add screenshots.
- Keep it small. We don't merge rewrites of the whole project, even fast ones:
  too risky for a bot people use every day. Split big ideas into steps.

## License

Code is [MIT](LICENSE). The mushaf page images are not ours to license, so
check their terms before you reuse them.
