"use client";

import { usePathname, useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { Button } from "./Button";
import { chipClass } from "./chip";
import { Input } from "./Input";

const FIELDS = [
  { key: "era", label: "Era", placeholder: "e.g. Power Of The Dollar" },
  { key: "type", label: "Type", placeholder: "e.g. Demo" },
  { key: "quality", label: "Quality", placeholder: "e.g. CD" },
] as const;

export function FilterChips() {
  const router = useRouter();
  const pathname = usePathname();
  const params = useSearchParams();

  const [open, setOpen] = useState<string | null>(null);
  const [draft, setDraft] = useState<Record<string, string>>({});

  // Any filter change restarts pagination, so `offset` is always dropped.
  function push(next: URLSearchParams) {
    next.delete("offset");
    const qs = next.toString();
    router.push(qs ? `${pathname}?${qs}` : pathname);
  }

  function commit(key: string, value: string) {
    const next = new URLSearchParams(Array.from(params.entries()));
    if (value) next.set(key, value);
    else next.delete(key);
    push(next);
    setOpen(null);
  }

  function toggleHasLinks() {
    const cur = params.get("has_links");
    const next = new URLSearchParams(Array.from(params.entries()));
    if (cur === "true") next.set("has_links", "false");
    else if (cur === "false") next.delete("has_links");
    else next.set("has_links", "true");
    push(next);
  }

  function clearAll() {
    const keep = new URLSearchParams();
    const q = params.get("q");
    const trackerId = params.get("tracker_id");
    if (q) keep.set("q", q);
    if (trackerId) keep.set("tracker_id", trackerId);
    push(keep);
  }

  const hasLinks = params.get("has_links");
  const activeCount =
    FIELDS.filter((f) => params.get(f.key)).length + (hasLinks ? 1 : 0);

  return (
    <div className="flex flex-wrap items-center gap-2">
      {FIELDS.map((f) => {
        const v = params.get(f.key) ?? "";
        const active = !!v;
        const isOpen = open === f.key;
        return (
          <div key={f.key} className="relative">
            <button
              type="button"
              onClick={() => {
                setDraft((d) => ({ ...d, [f.key]: v }));
                setOpen(isOpen ? null : f.key);
              }}
              className={chipClass(active ? "active" : "idle", "text-[0.8125rem]")}
            >
              <span className="font-mono text-[0.625rem] uppercase tracking-wider opacity-70">
                {f.label}
              </span>
              {active ? (
                <span className="max-w-[14ch] truncate">{v}</span>
              ) : (
                <span className="text-faint">any</span>
              )}
            </button>
            {isOpen && (
              <div className="absolute z-20 top-full mt-2 w-72 rounded-lg border hairline bg-surface shadow-lg p-2">
                <Input
                  autoFocus
                  type="text"
                  name={`filter-${f.key}`}
                  aria-label={`Filter by ${f.label.toLowerCase()}`}
                  placeholder={f.placeholder}
                  value={draft[f.key] ?? ""}
                  onChange={(e) =>
                    setDraft((d) => ({ ...d, [f.key]: e.target.value }))
                  }
                  onKeyDown={(e) => {
                    if (e.key === "Enter") commit(f.key, draft[f.key] ?? "");
                    if (e.key === "Escape") setOpen(null);
                  }}
                  className="w-full h-9 px-2 bg-bg text-[0.875rem]"
                />
                <div className="mt-2 flex items-center justify-between text-xs">
                  <button
                    type="button"
                    onClick={() => commit(f.key, "")}
                    className="text-muted hover:text-fg px-2 py-1"
                  >
                    Clear
                  </button>
                  <button
                    type="button"
                    onClick={() => commit(f.key, draft[f.key] ?? "")}
                    className="font-medium text-accent px-2 py-1"
                  >
                    Apply
                  </button>
                </div>
              </div>
            )}
          </div>
        );
      })}

      <button
        type="button"
        onClick={toggleHasLinks}
        className={chipClass(
          hasLinks === "true" ? "active" : hasLinks === "false" ? "danger" : "idle",
          "text-[0.8125rem]"
        )}
        aria-pressed={hasLinks === "true"}
      >
        <span className="font-mono text-[0.625rem] uppercase tracking-wider opacity-70">
          Links
        </span>
        <span>
          {hasLinks === "true"
            ? "has links"
            : hasLinks === "false"
            ? "no links"
            : "any"}
        </span>
      </button>

      {activeCount > 0 && (
        <Button variant="link" onClick={clearAll} className="text-[0.75rem] ml-1">
          Clear filters
        </Button>
      )}
    </div>
  );
}
