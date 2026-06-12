import type { Entry } from "@/lib/types";
import { EmptyState } from "./EmptyState";
import { EntryRow } from "./EntryRow";
import { gridTemplate } from "./entryGrid";

export function EntryTable({
  entries,
  showTracker = false,
}: {
  entries: Entry[];
  showTracker?: boolean;
}) {
  if (entries.length === 0) {
    return (
      <EmptyState className="rounded-lg p-10">
        <p className="font-mono text-[11px] uppercase tracking-wider">
          No entries match
        </p>
        <p className="mt-2 text-sm">Try clearing a filter or broadening the search.</p>
      </EmptyState>
    );
  }

  return (
    <div>
      <EntryTableHeader showTracker={showTracker} />
      <ul role="list">
        {entries.map((entry) => (
          <EntryRow key={entry.id} entry={entry} showTracker={showTracker} />
        ))}
      </ul>
    </div>
  );
}

// Also used by the search loading skeleton, which mirrors the real table.
export function EntryTableHeader({ showTracker }: { showTracker: boolean }) {
  return (
    <div
      className="grid items-center gap-3 px-3 pb-2 text-[0.625rem] font-mono uppercase tracking-wider text-faint"
      style={{ gridTemplateColumns: gridTemplate(showTracker) }}
    >
      <span className="text-right">#</span>
      <span>Name</span>
      <span>Era</span>
      <span>Type</span>
      <span>Quality</span>
      <span>Leak</span>
      {showTracker && <span>Tracker</span>}
      <span className="text-right">Links</span>
    </div>
  );
}
