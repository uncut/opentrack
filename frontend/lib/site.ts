// Shared site identity for embed/SEO metadata. Pages repeat these in their
// own `openGraph` blocks because Next replaces (not merges) a parent's
// openGraph object when a child defines one.

export const SITE_NAME = "Tracker";

export const SITE_DESCRIPTION =
  "Index of TrackerHub spreadsheets — search and browse unreleased and leaked music catalogs.";

// Public origin of the deployed site, used to resolve absolute URLs in embed
// tags (og:url, og:image). Server-side only; falls back to localhost in dev.
export const SITE_URL = process.env.SITE_URL ?? "http://localhost:3000";
