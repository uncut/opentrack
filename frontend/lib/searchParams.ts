import type { EntryFilters } from "./types";

// The awaited shape of a page's `searchParams` prop.
export type SearchParams = { [k: string]: string | string[] | undefined };

export function getOne(sp: SearchParams, key: string): string | undefined {
  const v = sp[key];
  return Array.isArray(v) ? v[0] : v;
}

/** Entry filter keys shared by the tracker page and global search. */
export function parseEntryFilters(sp: SearchParams): EntryFilters {
  const hl = getOne(sp, "has_links");
  return {
    era: getOne(sp, "era") || undefined,
    type: getOne(sp, "type") || undefined,
    quality: getOne(sp, "quality") || undefined,
    has_links: hl === "true" ? true : hl === "false" ? false : undefined,
  };
}

/**
 * Rebuilds `basePath?query` from existing params, dropping and/or overriding
 * keys — the one way links preserve the current view's other filters.
 */
export function withQuery(
  basePath: string,
  sp: SearchParams,
  changes: { drop?: string[]; set?: Record<string, string | number> } = {}
): string {
  const out = new URLSearchParams();
  for (const [k, v] of Object.entries(sp)) {
    if (v === undefined || changes.drop?.includes(k)) continue;
    if (Array.isArray(v)) v.forEach((x) => out.append(k, x));
    else out.set(k, v);
  }
  for (const [k, v] of Object.entries(changes.set ?? {})) {
    out.set(k, String(v));
  }
  const qs = out.toString();
  return qs ? `${basePath}?${qs}` : basePath;
}
