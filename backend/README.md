# Tracker Backend

Go API service backed by Postgres. It migrates the database on startup, queues a first-boot TrackerHub import when the catalog is empty, and then schedules global refreshes with `REFRESH_INTERVAL` (`1h` by default).

```sh
cd backend
docker compose up --build
```

Public endpoints include `/api/health`, `/api/ready`, `/api/v1/trackers`, `/api/v1/search`, and `/api/v1/stats`.

In Docker Compose, the API is bound to `127.0.0.1:4444` for local-only direct access. A standalone system Nginx example is available at `nginx/tracker.conf`; it listens on port `80` and proxies `/api/` to `127.0.0.1:4444` without rewriting paths.

Admin refresh/job endpoints require a bearer token:

```http
Authorization: Bearer <ADMIN_API_KEY>
```

`ADMIN_API_KEY` is required and has no default — the server refuses to start
without it. For local development, set `DEV_MODE=true` to use the throwaway key
`dev-admin-key`. Override `ADMIN_API_KEY`, `DATABASE_URL`, `DEV_MODE`, `TRACKERHUB_URL`, `REFRESH_INTERVAL`, `REFRESH_WORKERS`, `REQUEST_TIMEOUT`, and `FAIL_FAST_REFRESH` with environment variables. `REFRESH_WORKERS` controls concurrent tracker fetch/parse jobs and defaults to `8`.
