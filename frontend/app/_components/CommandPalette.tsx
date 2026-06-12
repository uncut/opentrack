"use client";

import { Command } from "cmdk";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useState } from "react";
import { api } from "@/lib/api";
import type { TrackerLookup } from "@/lib/types";
import { SearchIcon } from "./icons";
import { Kbd } from "./Kbd";
import { Monogram } from "./Monogram";

type Props = {
  open: boolean;
  onOpenChange: (open: boolean) => void;
};

// cmdk renders group headings as plain divs; style them via attribute selector.
// Top padding differs per group, so callers append their own pt-*.
const GROUP_HEADING = `
  [&_[cmdk-group-heading]]:px-3
  [&_[cmdk-group-heading]]:pb-1.5
  [&_[cmdk-group-heading]]:font-mono
  [&_[cmdk-group-heading]]:text-[0.625rem]
  [&_[cmdk-group-heading]]:uppercase
  [&_[cmdk-group-heading]]:tracking-[0.18em]
  [&_[cmdk-group-heading]]:text-faint
`;

export function CommandPalette({ open, onOpenChange }: Props) {
  const router = useRouter();
  const [trackers, setTrackers] = useState<TrackerLookup[] | null>(null);
  const [query, setQuery] = useState("");

  useEffect(() => {
    if (!open) {
      // Reset query state when the dialog closes so the next open is fresh.
      const t = window.setTimeout(() => setQuery(""), 120);
      return () => window.clearTimeout(t);
    }
    if (trackers !== null) return;
    let cancelled = false;
    api
      .trackerLookup()
      .then((res) => {
        if (!cancelled) setTrackers(res.items);
      })
      .catch(() => {
        if (!cancelled) setTrackers([]);
      });
    return () => {
      cancelled = true;
    };
  }, [open, trackers]);

  const navigate = useCallback(
    (path: string) => {
      onOpenChange(false);
      router.push(path);
    },
    [onOpenChange, router]
  );

  const trimmed = query.trim();
  const canSearchEntries = trimmed.length > 1;

  // shouldFilter is false on the Dialog — we do our own substring match so the
  // "Search entries" action stays mounted regardless of query.
  const visibleTrackers = useMemo(() => {
    const items = trackers ?? [];
    if (!trimmed) return items.slice(0, 60);
    const q = trimmed.toLowerCase();
    return items
      .filter((t) => t.tracker_name.toLowerCase().includes(q))
      .slice(0, 80);
  }, [trackers, trimmed]);

  return (
    <Command.Dialog
      open={open}
      onOpenChange={onOpenChange}
      label="Command palette"
      shouldFilter={false}
      overlayClassName="fixed inset-0 z-40 bg-bg/70 backdrop-blur-sm data-[state=open]:animate-[shimmer-in_140ms_ease-out]"
      contentClassName="
        fixed z-50 left-1/2 top-[12vh] -translate-x-1/2 w-[min(640px,calc(100vw-2rem))]
        rounded-xl border hairline bg-surface overflow-hidden outline-none
        shadow-[0_30px_60px_-15px_rgba(0,0,0,0.55)]
        data-[state=open]:animate-[shimmer-in_140ms_ease-out]
      "
      className="flex flex-col"
    >
      <div className="flex items-center gap-3 px-4 h-12 border-b hairline">
        <SearchIcon className="size-4 text-muted shrink-0" />
        <Command.Input
          value={query}
          onValueChange={setQuery}
          placeholder="Search trackers — song, era, type…"
          className="
            flex-1 bg-transparent outline-none placeholder:text-faint
            text-[0.9375rem] max-sm:text-base
          "
        />
        <span className="hidden sm:inline-flex">
          <Kbd>esc</Kbd>
        </span>
      </div>

      <Command.List
        className="
          max-h-[60vh] overflow-y-auto p-1.5
          [&_[cmdk-list-sizer]]:flex [&_[cmdk-list-sizer]]:flex-col [&_[cmdk-list-sizer]]:gap-0.5
        "
      >
        {trackers === null ? (
          <div className="px-4 py-8 text-center font-mono text-[0.6875rem] uppercase tracking-wider text-faint">
            Loading…
          </div>
        ) : (
          <>
            <Command.Empty className="px-4 py-8 text-center text-[0.8125rem] text-muted">
              No matches for{" "}
              <span className="font-mono text-fg">{trimmed || "—"}</span>
            </Command.Empty>

            <Command.Group
              heading="Trackers"
              className={`${GROUP_HEADING} [&_[cmdk-group-heading]]:pt-2`}
            >
              {visibleTrackers.map((t) => (
                <Command.Item
                  key={t.id}
                  value={`${t.tracker_name} #${t.id}`}
                  onSelect={() => navigate(`/trackers/${t.id}`)}
                  className="
                    flex items-center gap-3 px-2.5 h-10 rounded-md cursor-pointer
                    text-[0.875rem] text-fg
                    data-[selected=true]:bg-fg/[0.06]
                    data-[selected=true]:[--accent-bar:1]
                    relative
                  "
                >
                  <span
                    aria-hidden
                    className="absolute left-0 top-1/2 -translate-y-1/2 h-5 w-[2px] rounded-full bg-accent opacity-0 data-[selected=true]:opacity-100 transition-opacity"
                  />
                  <Monogram name={t.tracker_name} size={28} />
                  <span className="flex-1 truncate font-medium">
                    {t.tracker_name}
                  </span>
                  <span className="font-mono text-[0.6875rem] tabular-nums text-faint">
                    {t.entry_count.toLocaleString()}
                  </span>
                </Command.Item>
              ))}
            </Command.Group>

            {canSearchEntries && (
              <Command.Group
                heading="Actions"
                className={`${GROUP_HEADING} [&_[cmdk-group-heading]]:pt-3`}
              >
                <Command.Item
                  value={`__search__:${trimmed}`}
                  onSelect={() =>
                    navigate(`/search?q=${encodeURIComponent(trimmed)}`)
                  }
                  className="
                    flex items-center gap-3 px-2.5 h-10 rounded-md cursor-pointer
                    text-[0.875rem]
                    data-[selected=true]:bg-fg/[0.06]
                  "
                >
                  <span className="grid place-items-center size-7 rounded-md bg-accent-soft text-accent">
                    <svg
                      viewBox="0 0 24 24"
                      fill="none"
                      stroke="currentColor"
                      strokeWidth="1.6"
                      className="size-3.5"
                      aria-hidden
                    >
                      <path d="M5 12h14M13 6l6 6-6 6" strokeLinecap="round" />
                    </svg>
                  </span>
                  <span className="flex-1 truncate">
                    Search every entry for{" "}
                    <span className="font-mono text-fg">“{trimmed}”</span>
                  </span>
                  <kbd className="font-mono text-[0.625rem] text-faint">↵</kbd>
                </Command.Item>
              </Command.Group>
            )}
          </>
        )}
      </Command.List>

      <footer className="flex items-center justify-between px-3 h-8 border-t hairline bg-bg/50">
        <div className="flex items-center gap-3 text-[0.625rem] font-mono uppercase tracking-wider text-faint">
          <KbdHint label="navigate" keys={["↑", "↓"]} />
          <KbdHint label="open" keys={["↵"]} />
          <KbdHint label="close" keys={["esc"]} />
        </div>
        {trackers && (
          <span className="text-[0.625rem] font-mono tabular-nums text-faint">
            {trackers.length.toLocaleString()} trackers
          </span>
        )}
      </footer>
    </Command.Dialog>
  );
}

function KbdHint({ label, keys }: { label: string; keys: string[] }) {
  return (
    <span className="inline-flex items-center gap-1.5">
      <span className="flex items-center gap-0.5">
        {keys.map((k) => (
          <Kbd key={k} size="sm">
            {k}
          </Kbd>
        ))}
      </span>
      <span>{label}</span>
    </span>
  );
}

