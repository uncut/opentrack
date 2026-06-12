import { gridTemplate } from "@/app/_components/entryGrid";
import { EntryTableHeader } from "@/app/_components/EntryTable";
import { Skeleton } from "@/app/_components/Skeleton";

const ROWS = 10;
const CELL_WIDTHS = ["w-[80%]", "w-[70%]", "w-[50%]", "w-[60%]", "w-[80%]", "w-[75%]"];

export default function SearchLoading() {
  return (
    <div className="mx-auto max-w-6xl px-4 sm:px-6 pt-5 pb-12">
      <div className="mb-4">
        <div className="h-12 rounded-lg border hairline bg-surface animate-pulse" />
      </div>

      <div className="mb-4 flex items-center gap-2 flex-wrap">
        {Array.from({ length: 4 }).map((_, i) => (
          <Skeleton key={i} className="h-8 w-24 rounded-full border hairline" />
        ))}
        <Skeleton className="ml-auto h-3 w-20 rounded" />
      </div>

      <div>
        <EntryTableHeader showTracker />
        <ul role="list">
          {Array.from({ length: ROWS }).map((_, i) => (
            <li
              key={i}
              className="grid items-center gap-3 px-3 py-2 rounded-md"
              style={{ gridTemplateColumns: gridTemplate(true) }}
            >
              <Skeleton className="h-3 w-6 rounded justify-self-end" />
              {CELL_WIDTHS.map((width, j) => (
                <Skeleton key={j} className={`h-3 rounded ${width}`} />
              ))}
              <Skeleton className="h-4 w-6 rounded-full justify-self-end" />
            </li>
          ))}
        </ul>
      </div>
    </div>
  );
}
