import Link from "next/link";
import { api } from "@/lib/api";
import { SITE_NAME } from "@/lib/site";
import type { EntryFilters } from "@/lib/types";
import {
  getOne,
  parseEntryFilters,
  withQuery,
  type SearchParams,
} from "@/lib/searchParams";
import { chipClass } from "@/app/_components/chip";
import { EmptyState } from "@/app/_components/EmptyState";
import { EntryTable } from "@/app/_components/EntryTable";
import { FilterChips } from "@/app/_components/FilterChips";
import { Pager } from "@/app/_components/Pager";
import { SearchTrigger } from "@/app/_components/SearchTrigger";

export const dynamic = "force-dynamic";

const SEARCH_DESCRIPTION =
  "Search the whole catalog by song name, era, type, or quality.";

export const metadata = {
  title: "Search",
  description: SEARCH_DESCRIPTION,
  openGraph: {
    type: "website",
    siteName: SITE_NAME,
    title: "Search",
    description: SEARCH_DESCRIPTION,
    url: "/search",
  },
  twitter: { card: "summary", title: "Search", description: SEARCH_DESCRIPTION },
};

const LIMIT = 100;

type SP = Promise<SearchParams>;

export default async function SearchPage({
  searchParams,
}: {
  searchParams: SP;
}) {
  const sp = await searchParams;
  const filters = parseFilters(sp);

  const hasAnyFilter =
    !!filters.q ||
    !!filters.era ||
    !!filters.type ||
    !!filters.quality ||
    filters.has_links !== undefined ||
    !!filters.tracker_id;

  const results = hasAnyFilter
    ? await api.search({ ...filters, limit: LIMIT })
    : null;

  return (
    <div className="mx-auto max-w-6xl px-4 sm:px-6 pt-5 pb-12">
      <div className="mb-4">
        <SearchTrigger
          size="lg"
          placeholder={
            filters.q
              ? `Refine — currently “${filters.q}”`
              : "Search trackers — song, era, type…"
          }
        />
      </div>

      <div className="mb-4 flex items-center gap-3 flex-wrap">
        <FilterChips />
        {filters.tracker_id && (
          <Link
            href={withQuery("/search", sp, { drop: ["tracker_id", "offset"] })}
            className={chipClass("active", "text-[0.78125rem]")}
          >
            <span className="font-mono text-[0.625rem] uppercase tracking-wider opacity-70">
              Tracker
            </span>
            <span>#{filters.tracker_id}</span>
            <span aria-hidden className="text-muted">
              ×
            </span>
          </Link>
        )}
        <p className="ml-auto font-mono text-[0.6875rem] text-faint tabular-nums">
          {results
            ? `${results.total.toLocaleString()} match${
                results.total === 1 ? "" : "es"
              }`
            : ""}
        </p>
      </div>

      {!hasAnyFilter ? (
        <EmptyState className="rounded-xl p-10 text-sm">
          <span className="font-mono text-[0.6875rem] uppercase tracking-wider">
            Type to search
          </span>
        </EmptyState>
      ) : (
        <>
          <EntryTable entries={results!.items} showTracker />
          <Pager
            total={results!.total}
            limit={LIMIT}
            offset={filters.offset ?? 0}
            basePath="/search"
            searchParams={sp}
          />
        </>
      )}
    </div>
  );
}

function parseFilters(sp: SearchParams): EntryFilters {
  const trackerIdRaw = getOne(sp, "tracker_id");
  return {
    ...parseEntryFilters(sp),
    q: getOne(sp, "q") || undefined,
    tracker_id: trackerIdRaw ? parseInt(trackerIdRaw, 10) || undefined : undefined,
    offset: parseInt(getOne(sp, "offset") ?? "0", 10) || 0,
  };
}
