import { Suspense } from "react";
import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ApiError, api, publicApiPath } from "@/lib/api";
import { SITE_NAME } from "@/lib/site";
import type { Entry, Paginated, Sheet, Tracker } from "@/lib/types";
import { isSafeUrl, toStr } from "@/lib/format";
import { getOne, parseEntryFilters, type SearchParams } from "@/lib/searchParams";
import { DangerBox } from "@/app/_components/DangerBox";
import { EmptyState } from "@/app/_components/EmptyState";
import { EntryListSkeleton } from "@/app/_components/EntryListSkeleton";
import { FilterChips } from "@/app/_components/FilterChips";
import { EraSection } from "@/app/_components/EraSection";
import { Monogram } from "@/app/_components/Monogram";
import { ParseStateNotice } from "@/app/_components/ParseStateNotice";
import { SheetPills } from "@/app/_components/SheetPills";

export const dynamic = "force-dynamic";

type SP = Promise<SearchParams>;

// Embed metadata so a shared tracker link unfurls with the artist name, a
// data summary, and era artwork. The api.tracker fetch is deduped with the
// page body's via the fetch cache (same URL + revalidate).
export async function generateMetadata({
  params,
}: {
  params: Promise<{ id: string }>;
}): Promise<Metadata> {
  const { id: idStr } = await params;
  const id = parseInt(idStr, 10);
  if (Number.isNaN(id)) notFound();

  let tracker: Tracker;
  try {
    tracker = await api.tracker(id);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    // Embeds are decoration — a flaky API must not take the page down.
    return {};
  }

  const name = tracker.tracker_name || "Untitled tracker";
  const description = trackerDescription(tracker);
  // First era's artwork as the embed image; skipped when there is none.
  const image = await api
    .trackerEras(id)
    .then((eras) =>
      eras.items.length > 0
        ? publicApiPath(`/v1/era-images/${eras.items[0].image_id}`)
        : null
    )
    .catch(() => null);

  return {
    title: name,
    description,
    alternates: { canonical: `/trackers/${id}` },
    openGraph: {
      type: "website",
      siteName: SITE_NAME,
      title: name,
      description,
      url: `/trackers/${id}`,
      ...(image ? { images: [{ url: image, alt: `${name} era artwork` }] } : {}),
    },
    twitter: {
      card: "summary",
      title: name,
      description,
      ...(image ? { images: [image] } : {}),
    },
  };
}

function trackerDescription(tracker: Tracker): string {
  const parts: string[] = [];
  if (tracker.entry_count) {
    parts.push(`${tracker.entry_count.toLocaleString("en-US")} catalogued entries`);
  }
  if (tracker.credits) {
    parts.push(`maintained by ${tracker.credits}`);
  }
  parts.push("unreleased & leaked music catalog");
  return parts.join(" · ");
}

// Entries are the only slow data on this page, so only they live behind a
// Suspense boundary; the header, pills and chips render immediately from
// cached data and stay on screen across sheet/filter navigations.
//
// The boundary is KEYED by (id, sheet, filters): loading.tsx only covers
// navigations that ENTER this segment, and when just the search params change
// Next re-renders the same segment while keeping the old content visible
// until the new render finishes — on big trackers that looks like the click
// did nothing. The key forces the boundary to remount per view, so the
// skeleton appears immediately while the new sheet loads.
export default async function TrackerPage({
  params,
  searchParams,
}: {
  params: Promise<{ id: string }>;
  searchParams: SP;
}) {
  const { id: idStr } = await params;
  const id = parseInt(idStr, 10);
  if (Number.isNaN(id)) notFound();

  const sp = await searchParams;
  const filters = parseEntryFilters(sp);
  const sheetFilter = getOne(sp, "sheet") ?? null;
  const viewKey = JSON.stringify([id, sheetFilter, filters]);

  let tracker;
  try {
    tracker = await api.tracker(id);
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) notFound();
    throw e;
  }

  // No silent fallbacks: if sheets or entries fail to load, say so with the
  // actual error rather than rendering a convincing-but-empty page.
  // (Production error boundaries mask server error messages, so render the
  // failure here where the message is still available.)
  let loadError: string | null = null;
  let sheets = { items: [] as Sheet[], limit: 0, offset: 0, total: 0 };
  try {
    sheets = await api.trackerSheets(id);
  } catch (e) {
    loadError = formatLoadError(e);
  }

  // Created once and NOT awaited here: the header counts and the entry list
  // below consume this same promise inside their own Suspense boundaries, so
  // the page shell streams immediately while entries load.
  const entriesPromise = loadError
    ? null
    : api.trackerEntriesAll(id, {
        ...filters,
        sheet: sheetFilter ?? undefined,
      });

  return (
    <div className="mx-auto max-w-6xl px-4 sm:px-6 pt-5 pb-12">
      <nav
        aria-label="Breadcrumb"
        className="mb-3 text-[0.6875rem] font-mono text-muted flex items-center gap-2"
      >
        <Link href="/" className="hover:text-fg">
          ← Index
        </Link>
        <span className="text-faint">·</span>
        <span className="text-faint">#{tracker.id}</span>
      </nav>

      <header className="flex items-center gap-4 mb-6">
        <Monogram name={tracker.tracker_name || "Untitled"} size={56} />
        <div className="flex-1 min-w-0">
          <div className="flex items-baseline gap-3 flex-wrap">
            <h1 className="text-2xl sm:text-3xl font-semibold tracking-tight text-balance truncate">
              {tracker.tracker_name || "Untitled tracker"}
            </h1>
            {tracker.flags?.includes("best_of") && (
              <span className="font-mono text-[0.625rem] uppercase tracking-wider text-accent border border-accent/40 rounded px-1.5 py-0.5">
                ★ Best
              </span>
            )}
          </div>
          <dl className="mt-2 flex flex-wrap items-baseline gap-x-4 gap-y-1 font-mono text-[0.6875rem] uppercase tracking-wider">
            {entriesPromise && (
              <Suspense
                key={`entries-${viewKey}`}
                fallback={<Meta label="Entries" value="…" />}
              >
                <EntriesMeta promise={entriesPromise} />
              </Suspense>
            )}
            <Meta label="Sheets" value={sheets.items.length.toLocaleString()} />
            {entriesPromise && (
              <Suspense
                key={`eras-${viewKey}`}
                fallback={<Meta label="Eras" value="…" />}
              >
                <ErasMeta promise={entriesPromise} />
              </Suspense>
            )}
            {tracker.credits && (
              <Meta label="Credits" value={tracker.credits} />
            )}
            {tracker.up_to_date && (
              <Meta label="Status" value={tracker.up_to_date} />
            )}
            {isSafeUrl(tracker.url) && (
              <a
                href={tracker.url}
                target="_blank"
                rel="noopener noreferrer"
                className="text-muted hover:text-fg underline decoration-line decoration-1 underline-offset-4 normal-case tracking-normal"
              >
                source ↗
              </a>
            )}
          </dl>
        </div>
      </header>

      <ParseStateNotice tracker={tracker} />

      <section>
        <SheetPills
          sheets={sheets.items}
          active={sheetFilter}
          basePath={`/trackers/${id}`}
          searchParams={sp}
        />

        <div className="flex items-center justify-end mb-3">
          <FilterChips />
        </div>

        {!entriesPromise ? (
          <LoadErrorBox message={loadError ?? "unknown error"} />
        ) : (
          <Suspense key={viewKey} fallback={<EntryListSkeleton />}>
            <EntryList id={id} entriesPromise={entriesPromise} />
          </Suspense>
        )}
      </section>
    </div>
  );
}

async function EntryList({
  id,
  entriesPromise,
}: {
  id: number;
  entriesPromise: Promise<Paginated<Entry>>;
}) {
  let loadError: string | null = null;
  let entries = { items: [] as Entry[], limit: 0, offset: 0, total: 0 };
  // Era artwork is decoration — if it fails to load, the page still works.
  let eras: { items: Array<{ era_key: string; image_id: number }>; total: number } =
    { items: [], total: 0 };
  try {
    [entries, eras] = await Promise.all([
      entriesPromise,
      api.trackerEras(id).catch(() => ({ items: [], total: 0 })),
    ]);
  } catch (e) {
    loadError = formatLoadError(e);
  }

  if (loadError) {
    return <LoadErrorBox message={loadError} />;
  }

  const eraGroups = groupByEra(entries.items);
  const eraImageByKey = new Map(
    eras.items.map((item) => [
      item.era_key,
      publicApiPath(`/v1/era-images/${item.image_id}`),
    ])
  );

  if (eraGroups.length === 0) {
    return (
      <EmptyState className="rounded-xl p-10 text-sm">
        No entries match the current filters.
      </EmptyState>
    );
  }

  return (
    <ul role="list" className="space-y-2">
      {eraGroups.map((group) => (
        <EraSection
          key={group.era}
          era={group.era}
          entries={group.entries}
          image={eraImageByKey.get(group.era.toLowerCase()) ?? null}
        />
      ))}
    </ul>
  );
}

async function EntriesMeta({ promise }: { promise: Promise<Paginated<Entry>> }) {
  let entries: Paginated<Entry>;
  try {
    entries = await promise;
  } catch {
    // The list body renders the actual error; the count just disappears.
    return null;
  }
  return <Meta label="Entries" value={entries.items.length.toLocaleString()} />;
}

async function ErasMeta({ promise }: { promise: Promise<Paginated<Entry>> }) {
  let entries: Paginated<Entry>;
  try {
    entries = await promise;
  } catch {
    return null;
  }
  return (
    <Meta label="Eras" value={groupByEra(entries.items).length.toLocaleString()} />
  );
}

function LoadErrorBox({ message }: { message: string }) {
  return (
    <DangerBox role="alert" className="rounded-xl p-6 text-sm">
      <p className="text-danger font-medium">
        Failed to load this tracker&apos;s entries.
      </p>
      <code className="block mt-2 font-mono text-[0.6875rem] text-danger/80 whitespace-pre-wrap break-all">
        {message}
      </code>
    </DangerBox>
  );
}

function formatLoadError(e: unknown): string {
  return e instanceof ApiError
    ? `API error ${e.status}: ${e.message}`
    : e instanceof Error
      ? e.message
      : "unknown error";
}

function Meta({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-baseline gap-1.5">
      <dt className="text-faint">{label}</dt>
      <dd className="text-fg normal-case tracking-normal">{value}</dd>
    </div>
  );
}

// Groups case-insensitively: source sheets are often inconsistent about
// casing ("Working On Dying" vs "Working on Dying") and exact-string grouping
// splits one era into two. The first-seen casing is used as the label.
function groupByEra(
  entries: Entry[]
): Array<{ era: string; entries: Entry[] }> {
  const map = new Map<string, Entry[]>();
  const labels = new Map<string, string>();
  const order: string[] = [];
  for (const entry of entries) {
    const era = toStr(entry.era).trim() || "Uncategorized";
    const key = era.toLowerCase();
    if (!map.has(key)) {
      order.push(key);
      map.set(key, []);
      labels.set(key, era);
    }
    map.get(key)!.push(entry);
  }
  return order.map((key) => ({
    era: labels.get(key)!,
    entries: map.get(key)!,
  }));
}
