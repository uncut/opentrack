import type {
  Entry,
  EntryFilters,
  EraImage,
  Job,
  Paginated,
  ParseError as ParseErrorItem,
  Sheet,
  Stats,
  Tracker,
  TrackerLookup,
} from "./types";

const BASE = process.env.NEXT_PUBLIC_API_BASE ?? "/api";

function isAbsolute(base: string) {
  return /^https?:\/\//i.test(base);
}

function buildUrl(path: string, query?: Record<string, unknown>) {
  const base = BASE.endsWith("/") ? BASE.slice(0, -1) : BASE;
  const suffix = path.startsWith("/") ? path : `/${path}`;
  const isServer = typeof window === "undefined";

  let url: URL;
  if (isAbsolute(base)) {
    url = new URL(base + suffix);
  } else if (isServer) {
    const origin = process.env.NEXT_SERVER_API_ORIGIN ?? "http://127.0.0.1:4444";
    url = new URL(base + suffix, origin);
  } else {
    url = new URL(base + suffix, window.location.origin);
  }

  if (query) {
    for (const [k, v] of Object.entries(query)) {
      if (v === undefined || v === null || v === "") continue;
      url.searchParams.set(k, String(v));
    }
  }
  return url.toString();
}

// Browser-reachable URL for an API path — for <img src> and friends, where
// the SERVER origin (used by server-side fetches) would be wrong.
export function publicApiPath(path: string) {
  const base = BASE.endsWith("/") ? BASE.slice(0, -1) : BASE;
  return base + (path.startsWith("/") ? path : `/${path}`);
}

export class ApiError extends Error {
  status: number;
  constructor(status: number, message: string) {
    super(message);
    this.status = status;
  }
}

type FetchOpts = RequestInit & {
  query?: Record<string, unknown>;
  token?: string;
  revalidate?: number | false;
};

// Server-side request logging: every SSR fetch to the Go API is one line on
// stdout (visible via `docker logs` on the frontend container). Client-side
// fetches stay silent — the browser's network tab already covers those.
const logApi = typeof window === "undefined";

function apiLog(line: string) {
  if (logApi) console.log(`[api] ${new Date().toISOString()} ${line}`);
}

async function request<T>(path: string, opts: FetchOpts = {}): Promise<T> {
  const { query, token, revalidate, headers, ...rest } = opts;
  const url = buildUrl(path, query);
  const init: RequestInit & { next?: { revalidate?: number | false } } = {
    ...rest,
    headers: {
      "Accept": "application/json",
      ...(token ? { Authorization: `Bearer ${token}` } : {}),
      ...(headers ?? {}),
    },
  };
  if (revalidate !== undefined) {
    init.next = { revalidate };
  }

  const started = Date.now();
  let res: Response;
  try {
    res = await fetch(url, init);
  } catch (e) {
    apiLog(
      `${rest.method ?? "GET"} ${url} FETCH FAILED after ${Date.now() - started}ms: ${
        e instanceof Error ? e.message : String(e)
      }`
    );
    throw e;
  }
  if (!res.ok) {
    let message = `HTTP ${res.status}`;
    try {
      const body = (await res.json()) as { error?: string };
      if (body?.error) message = body.error;
    } catch {}
    apiLog(
      `${rest.method ?? "GET"} ${url} -> ${res.status} in ${Date.now() - started}ms: ${message}`
    );
    throw new ApiError(res.status, message);
  }
  apiLog(`${rest.method ?? "GET"} ${url} -> ${res.status} in ${Date.now() - started}ms`);
  if (res.status === 204) return undefined as T;
  return (await res.json()) as T;
}

export const api = {
  trackers(params?: { limit?: number; offset?: number }) {
    return request<Paginated<Tracker>>("/v1/trackers", {
      query: params,
      revalidate: 60,
    });
  },
  trackerLookup() {
    return request<{ items: TrackerLookup[] }>("/v1/trackers/lookup", {
      revalidate: 60,
    });
  },
  tracker(id: number) {
    return request<Tracker>(`/v1/trackers/${id}`, { revalidate: 60 });
  },
  trackerSheets(id: number) {
    return request<Paginated<Sheet>>(`/v1/trackers/${id}/sheets`, {
      revalidate: 60,
    });
  },
  trackerEras(id: number) {
    return request<{ items: EraImage[]; total: number }>(
      `/v1/trackers/${id}/eras`,
      { revalidate: 60 }
    );
  },
  trackerEntries(id: number, filters?: EntryFilters) {
    return request<Paginated<Entry>>(`/v1/trackers/${id}/entries`, {
      query: filters as Record<string, unknown>,
      revalidate: 30,
    });
  },
  async trackerEntriesAll(
    id: number,
    filters?: Omit<EntryFilters, "limit" | "offset">
  ): Promise<Paginated<Entry>> {
    const PAGE = 500;
    const SAFETY = 50_000;
    // no-store on purpose: most page responses exceed Next's 2MB data-cache
    // limit, so only degenerate (empty/partial) responses are small enough to
    // be cached — and a cached empty first page is then served stale forever,
    // because every healthy revalidation result is too big to overwrite it.
    const first = await request<Paginated<Entry>>(
      `/v1/trackers/${id}/entries`,
      {
        query: { ...(filters as Record<string, unknown>), limit: PAGE, offset: 0 },
        cache: "no-store",
      }
    );
    if (first.total <= first.items.length) return first;
    const started = Date.now();
    const pages: Promise<Paginated<Entry>>[] = [];
    for (
      let offset = first.items.length;
      offset < first.total && offset < SAFETY;
      offset += PAGE
    ) {
      pages.push(
        request<Paginated<Entry>>(`/v1/trackers/${id}/entries`, {
          query: { ...(filters as Record<string, unknown>), limit: PAGE, offset },
          cache: "no-store",
        })
      );
    }
    const rest = await Promise.all(pages);
    const items = [...first.items, ...rest.flatMap((p) => p.items)];
    apiLog(
      `entriesAll tracker=${id} total=${first.total} pages=${pages.length + 1} got=${items.length} in ${Date.now() - started}ms`
    );
    if (items.length < Math.min(first.total, SAFETY)) {
      apiLog(
        `entriesAll tracker=${id} SHORT READ: expected ${first.total}, got ${items.length}`
      );
    }
    return {
      items,
      total: first.total,
      limit: first.limit,
      offset: 0,
    };
  },
  search(filters: EntryFilters) {
    return request<Paginated<Entry>>("/v1/search", {
      query: filters as Record<string, unknown>,
      revalidate: 30,
    });
  },
  stats() {
    return request<Stats>("/v1/stats", { revalidate: 60 });
  },
  admin: {
    parseErrors(token: string, params?: { limit?: number; offset?: number }) {
      return request<Paginated<ParseErrorItem>>("/v1/parse-errors", {
        token,
        query: params,
        cache: "no-store",
      });
    },
    refreshGlobal(token: string) {
      return request<Job>("/v1/admin/refresh/global", {
        method: "POST",
        token,
        cache: "no-store",
      });
    },
    refreshTracker(token: string, id: number) {
      return request<Job>(`/v1/admin/refresh/trackers/${id}`, {
        method: "POST",
        token,
        cache: "no-store",
      });
    },
    jobs(token: string, params?: { limit?: number; offset?: number }) {
      return request<Paginated<Job>>("/v1/admin/jobs", {
        token,
        query: params,
        cache: "no-store",
      });
    },
    job(token: string, id: number) {
      return request<Job>(`/v1/admin/jobs/${id}`, {
        token,
        cache: "no-store",
      });
    },
  },
};
