import { Skeleton } from "./_components/Skeleton";
import { TrackerCardSkeleton } from "./_components/TrackerCardSkeleton";
import { TrackerGrid } from "./_components/TrackerGrid";

const PLACEHOLDER_COUNT = 24;

export default function HomeLoading() {
  return (
    <div className="mx-auto max-w-[1600px] px-4 sm:px-6 pt-5 pb-12">
      <section className="flex flex-wrap items-center gap-x-6 gap-y-3 mb-4">
        <div className="flex items-baseline gap-x-5 gap-y-1 flex-wrap font-mono text-[0.6875rem] uppercase tracking-wider">
          {(["Trackers", "Sheets", "Entries"] as const).map((label) => (
            <div key={label} className="flex items-baseline gap-1.5">
              <span className="text-faint">{label}</span>
              <Skeleton className="h-3 w-10 rounded" />
            </div>
          ))}
        </div>
        <div className="flex-1 min-w-[260px]">
          <div className="h-10 rounded-lg border hairline bg-surface animate-pulse" />
        </div>
      </section>

      <TrackerGrid>
        {Array.from({ length: PLACEHOLDER_COUNT }).map((_, i) => (
          <li key={i}>
            <TrackerCardSkeleton />
          </li>
        ))}
      </TrackerGrid>
    </div>
  );
}
