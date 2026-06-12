// Throwaway mock of the Go API for local frontend debugging. Serves two
// trackers with two sheets each so navigation flows can be exercised without
// the real database. Run: node mock-api.mjs (listens on 4444).
import http from "node:http";

const SHEETS = {
  1: [
    { id: 10, tracker_id: 1, name: "Sheet Alpha", entry_count: 700 },
    { id: 11, tracker_id: 1, name: "Sheet Beta", entry_count: 30 },
  ],
  2: [
    { id: 20, tracker_id: 2, name: "Main", entry_count: 40 },
    { id: 21, tracker_id: 2, name: "Stems", entry_count: 15 },
  ],
};

function makeEntries(trackerId) {
  const out = [];
  let id = trackerId * 100000;
  for (const sheet of SHEETS[trackerId]) {
    for (let i = 1; i <= sheet.entry_count; i++) {
      out.push({
        id: id++,
        tracker_id: trackerId,
        tracker_name: trackerId === 1 ? "Artist One" : "Artist Two",
        tracker_url: "https://example.com",
        sheet_id: sheet.id,
        sheet_name: sheet.name,
        row_number: i,
        era: `Era ${1 + (i % 3)}`,
        name: `Song ${sheet.name} ${i}`,
        type: "Demo",
        quality: "CDQ",
        leak_date: "2024-01-01",
        links: i % 2 === 0 ? ["https://example.com/file"] : [],
      });
    }
  }
  return out;
}

const ENTRIES = { 1: makeEntries(1), 2: makeEntries(2) };

const TRACKERS = [1, 2].map((id) => ({
  id,
  tracker_name: id === 1 ? "Artist One" : "Artist Two",
  url: "https://example.com",
  parse_status: "ok",
  missing_from_hub: false,
  entry_count: ENTRIES[id].length,
  flags: [],
}));

function json(res, body) {
  res.writeHead(200, { "content-type": "application/json" });
  res.end(JSON.stringify(body));
}

http
  .createServer((req, res) => {
    const url = new URL(req.url, "http://localhost");
    const p = url.pathname;
    console.log(new Date().toISOString(), req.method, req.url);

    let m;
    if (p === "/api/health") return json(res, { ok: true });
    if (p === "/api/v1/trackers")
      return json(res, { items: TRACKERS, limit: 50, offset: 0, total: 2 });
    if (p === "/api/v1/trackers/lookup")
      return json(res, {
        items: TRACKERS.map((t) => ({
          id: t.id,
          tracker_name: t.tracker_name,
          entry_count: t.entry_count,
          has_image: false,
        })),
      });
    if ((m = p.match(/^\/api\/v1\/trackers\/(\d+)$/))) {
      const t = TRACKERS.find((t) => t.id === Number(m[1]));
      if (!t) {
        res.writeHead(404, { "content-type": "application/json" });
        return res.end(JSON.stringify({ error: "not found" }));
      }
      return json(res, t);
    }
    if ((m = p.match(/^\/api\/v1\/trackers\/(\d+)\/sheets$/))) {
      const items = SHEETS[Number(m[1])] ?? [];
      return json(res, { items, limit: items.length, offset: 0, total: items.length });
    }
    if ((m = p.match(/^\/api\/v1\/trackers\/(\d+)\/eras$/))) {
      // Tracker 1 has era artwork so embed metadata (og:image) can be tested.
      if (Number(m[1]) === 1)
        return json(res, {
          items: [
            { era: "Era 1", era_key: "era 1", image_id: 1, image_url: "/api/v1/era-images/1" },
          ],
          total: 1,
        });
      return json(res, { items: [], total: 0 });
    }
    if ((m = p.match(/^\/api\/v1\/trackers\/(\d+)\/entries$/))) {
      let items = ENTRIES[Number(m[1])] ?? [];
      const sheet = url.searchParams.get("sheet");
      if (sheet) items = items.filter((e) => e.sheet_name === sheet);
      const limit = Math.min(Number(url.searchParams.get("limit") || 50), 500);
      const offset = Number(url.searchParams.get("offset") || 0);
      return json(res, {
        items: items.slice(offset, offset + limit),
        limit,
        offset,
        total: items.length,
      });
    }
    if (p === "/api/v1/stats") return json(res, { trackers: 2, entries: 785 });

    // Admin surface (parse-errors included) requires the bearer token, like
    // the real API. Mock token: dev-admin-key.
    if (p === "/api/v1/parse-errors" || p.startsWith("/api/v1/admin/")) {
      if (req.headers.authorization !== "Bearer dev-admin-key") {
        res.writeHead(401, { "content-type": "application/json" });
        return res.end(
          JSON.stringify({ error: "missing or invalid bearer token" })
        );
      }
      if (p === "/api/v1/parse-errors")
        return json(res, {
          items: [
            {
              id: 1,
              tracker_id: 1,
              tracker_name: "Artist One",
              source: "https://example.com",
              error_type: "zero_entry_sheet",
              error:
                'sheet "Misc": found a header at row 1 but parsed 0 entries from 12 non-empty rows — needs manual review',
              created_at: new Date().toISOString(),
            },
          ],
          limit: 100,
          offset: 0,
          total: 1,
        });
      if (p === "/api/v1/admin/jobs")
        return json(res, {
          items: [
            {
              id: 1,
              scope: "global",
              status: "succeeded",
              requested_at: new Date().toISOString(),
              started_at: new Date().toISOString(),
              finished_at: new Date().toISOString(),
            },
          ],
          limit: 25,
          offset: 0,
          total: 1,
        });
      if (p === "/api/v1/admin/refresh/global")
        return json(res, { id: 2, scope: "global", status: "queued" });
    }

    res.writeHead(404, { "content-type": "application/json" });
    res.end(JSON.stringify({ error: "mock: no route " + p }));
  })
  .listen(4444, "127.0.0.1", () => console.log("mock api on 127.0.0.1:4444"));
