# Tracker frontend

Next.js (App Router) UI for the tracker catalog. Server components fetch from
the Go API (`NEXT_SERVER_API_ORIGIN`, defaults to `http://localhost:4444` in
dev); every filter, search query, and page offset lives in the URL.

## Development

Runs against a bundled mock API, so no backend or database is needed:

```sh
bun install
node mock-api.mjs   # mock of the Go API on :4444
bun run dev         # Next.js dev server on :3000
```

Open http://localhost:3000. The admin page (`/admin`) accepts the mock's dev
token `dev-admin-key`.

## Scripts

- `bun run dev` — dev server (Turbopack)
- `bun run build` — production build
- `bun run lint` — ESLint

## Layout

- `app/` — routes: `/` (tracker index), `/trackers/[id]`, `/search`, `/stats`, `/admin`
- `app/_components/` — shared UI components
- `lib/` — API client (`api.ts`), shared types, formatting helpers
- `mock-api.mjs` — standalone mock of the backend API for frontend development
