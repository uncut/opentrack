import { Skeleton } from "@/app/_components/Skeleton";

// The admin page is fully token-gated, so the skeleton mirrors only the lock
// screen — no job-table chrome before auth state is known.
export default function AdminLoading() {
  return (
    <div className="mx-auto max-w-5xl px-4 sm:px-6 pt-5 pb-12">
      <section className="border hairline rounded-lg p-4 bg-surface">
        <div className="grid gap-2">
          <Skeleton className="h-3 w-36 rounded" />
          <div className="flex gap-2">
            <Skeleton className="h-10 flex-1 rounded-md border hairline" />
            <Skeleton className="h-10 w-24 rounded-md" />
          </div>
        </div>
      </section>
    </div>
  );
}
