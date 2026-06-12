import Link from "next/link";
import type { Tracker } from "@/lib/types";
import { num, isSafeImageDataUri } from "@/lib/format";
import { Monogram } from "./Monogram";

export function TrackerCard({ tracker }: { tracker: Tracker }) {
  const name = tracker.tracker_name || "Untitled";
  const entryCount = num(tracker.entry_count);
  const isBest = tracker.flags?.includes("best_of");
  const image = isSafeImageDataUri(tracker.image_data_uri) ? tracker.image_data_uri : null;
  const problem =
    tracker.parse_status === "failed"
      ? "parse failed"
      : tracker.missing_from_hub
        ? "gone from hub"
        : null;

  return (
    <Link
      href={`/trackers/${tracker.id}`}
      className="group relative flex flex-col rounded-xl overflow-hidden bg-surface border hairline hover:border-fg/30"
    >
      <div className="relative aspect-[4/5] overflow-hidden bg-surface-2">
        {image ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={image}
            alt={name}
            loading="lazy"
            decoding="async"
            className="absolute inset-0 size-full object-cover group-hover:scale-[1.03] transition-transform duration-500 ease-out"
          />
        ) : (
          <Monogram name={name} fill />
        )}
        <div className="absolute inset-0 bg-linear-to-t from-bg/70 via-transparent to-transparent pointer-events-none" />
        {isBest && (
          <span className="absolute top-2.5 left-2.5 inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-bg/70 backdrop-blur-sm border border-accent/50 font-mono text-[0.625rem] uppercase tracking-wider text-accent">
            ★ Best
          </span>
        )}
        {problem && (
          <span className="absolute top-2.5 right-2.5 inline-flex items-center px-2 py-0.5 rounded-full bg-bg/70 backdrop-blur-sm border border-danger/50 font-mono text-[0.625rem] uppercase tracking-wider text-danger">
            {problem}
          </span>
        )}
        <span className="absolute bottom-2 right-2.5 font-mono text-[0.625rem] tabular-nums text-fg/80 bg-bg/60 backdrop-blur-sm px-1.5 py-0.5 rounded">
          {entryCount.toLocaleString()}
        </span>
      </div>

      <div className="flex items-center justify-between gap-2 px-3.5 py-3">
        <h3 className="text-[0.9375rem] font-semibold truncate">{name}</h3>
        <DocIcon />
      </div>
    </Link>
  );
}

function DocIcon() {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      className="size-4 text-muted group-hover:text-fg shrink-0"
      aria-hidden
    >
      <path d="M14 3H7a2 2 0 0 0-2 2v14a2 2 0 0 0 2 2h10a2 2 0 0 0 2-2V8z" />
      <path d="M14 3v5h5" />
      <path d="M9 13h6M9 17h4" strokeLinecap="round" />
    </svg>
  );
}
