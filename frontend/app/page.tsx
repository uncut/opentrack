import { api } from "@/lib/api";
import { num } from "@/lib/format";
import { getOne, type SearchParams } from "@/lib/searchParams";
import { EmptyState } from "./_components/EmptyState";
import { SearchTrigger } from "./_components/SearchTrigger";
import { Pager } from "./_components/Pager";
import { TrackerCard } from "./_components/TrackerCard";
import { TrackerGrid } from "./_components/TrackerGrid";

export const dynamic = "force-dynamic";

const LIMIT = 96;

type SP = Promise<SearchParams>;

export default async function HomePage({ searchParams }: { searchParams: SP }) {
  const sp = await searchParams;
  const offset = parseInt(getOne(sp, "offset") ?? "0", 10) || 0;

  const [list, stats] = await Promise.all([
    api.trackers({ limit: LIMIT, offset }),
    api.stats().catch(() => null),
  ]);

  return (
    <div className="mx-auto max-w-[1600px] px-4 sm:px-6 pt-5 pb-12">
      <section className="flex flex-wrap items-center gap-x-6 gap-y-3 mb-4">
        {stats && (
          <dl className="flex items-baseline gap-x-5 gap-y-1 flex-wrap font-mono text-[0.6875rem] uppercase tracking-wider">
            <Counter label="Trackers" value={num(stats.trackers)} />
            <Counter label="Sheets" value={num(stats.sheets)} />
            <Counter label="Entries" value={num(stats.entries)} />
            {num(stats.parse_errors) > 0 && (
              <Counter
                label="Errors"
                value={num(stats.parse_errors)}
                tone="warning"
              />
            )}
          </dl>
        )}
        <div className="flex-1 min-w-[260px]">
          <SearchTrigger size="sm" />
        </div>
      </section>

      {list.items.length === 0 ? (
        <EmptyState className="rounded-xl p-16 text-sm">
          No trackers yet.
        </EmptyState>
      ) : (
        <TrackerGrid>
          {list.items.map((t) => (
            <li key={t.id}>
              <TrackerCard tracker={t} />
            </li>
          ))}
        </TrackerGrid>
      )}

      <Pager
        total={list.total}
        limit={LIMIT}
        offset={offset}
        basePath="/"
        searchParams={sp}
      />
    </div>
  );
}

function Counter({
  label,
  value,
  tone = "neutral",
}: {
  label: string;
  value: number;
  tone?: "neutral" | "warning";
}) {
  return (
    <div className="flex items-baseline gap-1.5">
      <dt className="text-faint">{label}</dt>
      <dd
        className={`tabular-nums ${
          tone === "warning" ? "text-warning" : "text-fg"
        }`}
      >
        {value.toLocaleString()}
      </dd>
    </div>
  );
}
