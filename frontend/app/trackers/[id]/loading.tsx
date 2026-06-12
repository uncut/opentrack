import { EntryListSkeleton } from "@/app/_components/EntryListSkeleton";
import { Skeleton } from "@/app/_components/Skeleton";

export default function TrackerLoading() {
  return (
    <div className="mx-auto max-w-6xl px-4 sm:px-6 pt-5 pb-12">
      <Skeleton className="mb-3 h-3 w-32 rounded" />

      <header className="flex items-center gap-4 mb-6">
        <Skeleton className="size-14 rounded-md" />
        <div className="flex-1 min-w-0 space-y-3">
          <Skeleton className="h-7 w-72 max-w-full rounded" />
          <div className="flex gap-3 flex-wrap">
            <Skeleton className="h-3 w-20 rounded" />
            <Skeleton className="h-3 w-16 rounded" />
            <Skeleton className="h-3 w-24 rounded" />
          </div>
        </div>
      </header>

      <div className="mb-5 flex gap-1.5 flex-wrap">
        {Array.from({ length: 4 }).map((_, i) => (
          <Skeleton key={i} className="h-8 w-24 rounded-full" />
        ))}
      </div>

      <EntryListSkeleton />
    </div>
  );
}
