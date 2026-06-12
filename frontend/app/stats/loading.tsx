import { StatCell, StatGrid } from "@/app/_components/StatCell";

export default function StatsLoading() {
  return (
    <div className="mx-auto max-w-4xl px-4 sm:px-6 pt-5 pb-12">
      <StatGrid>
        {(["Trackers", "Sheets", "Entries", "Parse errors"] as const).map(
          (label) => (
            <StatCell key={label} label={label}>
              <dd className="mt-1 h-7 w-24 bg-surface-2 rounded animate-pulse" />
            </StatCell>
          )
        )}
      </StatGrid>
    </div>
  );
}
