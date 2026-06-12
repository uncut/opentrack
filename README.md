# Tracker

A web index for TrackerHub-style spreadsheets — community-maintained catalogs of
unreleased and leaked music across hundreds of artists. A Go service scrapes the
source Google Sheets on a schedule, normalizes them into Postgres, and a Next.js
frontend makes the catalog browsable: drill into an artist's entries, search by
song name, era, type, or quality, and follow working links.

## Architecture

| Component | Path | Stack |
|---|---|---|
| API + scraper | [`backend/`](backend/) | Go, pgx, Postgres 17 |
| Web UI | [`frontend/`](frontend/) | Next.js (App Router), Tailwind |
| Orchestration | [`docker-compose.yml`](docker-compose.yml) | Postgres + API + frontend |

The backend migrates the database on startup, queues a first-boot TrackerHub
import when the catalog is empty, then refreshes every tracker on a schedule
(`REFRESH_INTERVAL`, default `1h`). The frontend talks to the API over the
compose network and exposes the read-only catalog plus a single token-gated
`/admin` route for forcing refreshes and inspecting parse errors.

## Quick start (Docker)

```sh
cp .env.example .env
# edit .env: set ADMIN_API_KEY and POSTGRES_PASSWORD (see comments in the file)
docker compose up --build
```

Then open http://localhost:9191. The API is on `127.0.0.1:4444`, Postgres on
`127.0.0.1:5532`. All ports bind to localhost only; an example Nginx config for
public deployment is in [`backend/nginx/tracker.conf`](backend/nginx/tracker.conf).

## Local development

Backend (needs a running Postgres, e.g. the compose `postgres` service):

```sh
cd backend
go test ./...
DEV_MODE=true go run ./cmd/api
```

Frontend (runs against a mock API, no backend required):

```sh
cd frontend
bun install
node mock-api.mjs   # mock backend on :4444
bun run dev         # Next.js on :3000
```

## Configuration

All configuration is via environment variables; [.env.example](.env.example)
documents every variable and which ones are required. `ADMIN_API_KEY` has no
default — the server refuses to start without it (set `DEV_MODE=true` locally to
use the throwaway `dev-admin-key`).

## License

[MIT](LICENSE)
