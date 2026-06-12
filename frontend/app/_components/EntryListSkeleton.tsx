// Placeholder for the era-section list; mirrors a collapsed EraSection's
// height so the swap from skeleton to data does not shift the page.
export function EntryListSkeleton({ rows = 6 }: { rows?: number }) {
  return (
    <ul role="list" className="space-y-2">
      {Array.from({ length: rows }).map((_, i) => (
        <li
          key={i}
          className="h-[5.25rem] rounded-xl bg-surface border hairline animate-pulse"
        />
      ))}
    </ul>
  );
}
