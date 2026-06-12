export function toStr(v: unknown): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "string") return v;
  if (typeof v === "number" || typeof v === "boolean") return String(v);
  if (Array.isArray(v)) return v.map(toStr).filter(Boolean).join(", ");
  if (typeof v === "object") {
    try {
      return JSON.stringify(v);
    } catch {
      return "";
    }
  }
  return String(v);
}

// Scraped spreadsheet data ends up in hrefs; only ever link to http(s) so a
// malicious sheet cell can't inject javascript:/data: URIs.
export function isSafeUrl(u: string | null | undefined): u is string {
  return typeof u === "string" && /^https?:\/\//i.test(u);
}

// image_data_uri comes from backend data; only render it if it is an actual
// inline raster image. This blocks a value being swapped for an external
// tracking-pixel URL (IP/referrer leak) or a data:image/svg+xml payload.
export function isSafeImageDataUri(u: string | null | undefined): u is string {
  return typeof u === "string" && /^data:image\/(png|jpe?g|webp|gif);base64,/i.test(u);
}

// Compact display label for an external link ("pillowcase.su", not the URL).
export function hostnameOf(href: string): string {
  try {
    return new URL(href).hostname.replace(/^www\./, "");
  } catch {
    return href;
  }
}

export function num(v: unknown, fallback = 0): number {
  if (typeof v === "number" && Number.isFinite(v)) return v;
  if (typeof v === "string") {
    const n = parseInt(v, 10);
    return Number.isFinite(n) ? n : fallback;
  }
  return fallback;
}
