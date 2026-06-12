import { Skeleton } from "./Skeleton";

export function TrackerCardSkeleton() {
  return (
    <div className="flex flex-col rounded-xl overflow-hidden bg-surface border hairline">
      <Skeleton className="aspect-[4/5]" />
      <div className="flex items-center justify-between gap-2 px-3.5 py-3">
        <Skeleton className="h-3 w-2/3 rounded" />
        <Skeleton className="size-4 rounded" />
      </div>
    </div>
  );
}
