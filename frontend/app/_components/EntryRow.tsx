"use client";

import Link from "next/link";
import { useState } from "react";
import type { Entry } from "@/lib/types";
import { isSafeUrl, toStr } from "@/lib/format";
import { gridTemplate } from "./entryGrid";
import { Field } from "./Field";
import { LinkChip } from "./LinkChip";
import { SubLabel } from "./SubLabel";

export function EntryRow({
  entry,
  showTracker,
}: {
  entry: Entry;
  showTracker: boolean;
}) {
  const [open, setOpen] = useState(false);
  const links = (entry.links ?? []).filter(isSafeUrl);
  const hasLinks = links.length > 0;
  const name = toStr(entry.name);
  const era = toStr(entry.era);
  const type = toStr(entry.type);
  const quality = toStr(entry.quality);
  const leakDate = toStr(entry.leak_date);

  return (
    <li>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className={`w-full grid items-center gap-3 px-3 py-2 rounded-md text-left text-sm ${
          open ? "bg-fg/[0.06]" : "hover:bg-fg/[0.04]"
        }`}
        style={{ gridTemplateColumns: gridTemplate(showTracker) }}
      >
        <span className="font-mono text-[0.6875rem] text-faint text-right tabular-nums">
          {entry.row_number ?? "·"}
        </span>
        <span className="truncate font-medium">
          {name || <span className="text-faint italic">untitled</span>}
        </span>
        <span className="truncate text-muted">{era || ""}</span>
        <span className="truncate text-muted text-[0.8125rem]">{type || ""}</span>
        <span className="truncate text-muted text-[0.8125rem]">
          {quality || ""}
        </span>
        <span className="font-mono text-[0.6875rem] text-muted tabular-nums">
          {leakDate || ""}
        </span>
        {showTracker && (
          <Link
            href={`/trackers/${entry.tracker_id}`}
            className="truncate text-muted hover:text-fg underline decoration-line decoration-1 underline-offset-4 text-[0.8125rem]"
            onClick={(e) => e.stopPropagation()}
          >
            {entry.tracker_name || `#${entry.tracker_id}`}
          </Link>
        )}
        <span className="text-right">
          {hasLinks ? (
            <span className="inline-flex items-center justify-center min-w-7 h-5 px-1.5 rounded-full font-mono text-[0.625rem] bg-accent-soft text-accent">
              {links.length}
            </span>
          ) : null}
        </span>
      </button>

      {open && (
        <div className="px-4 pb-5 pt-1">
          <div className="grid sm:grid-cols-2 gap-x-8 gap-y-3 text-sm">
            <Field label="Name" value={name} />
            <Field label="Era" value={era} />
            <Field label="Type" value={type} />
            <Field label="Quality" value={quality} />
            <Field label="Portion" value={toStr(entry.portion)} />
            <Field label="Length" value={toStr(entry.length)} mono />
            <Field label="File date" value={toStr(entry.file_date)} mono />
            <Field label="Leak date" value={leakDate} mono />
            <Field label="Sheet" value={entry.sheet_name ?? ""} mono />
            <Field
              label="Row"
              value={entry.row_number != null ? String(entry.row_number) : ""}
              mono
            />
          </div>

          {toStr(entry.notes) && (
            <div className="mt-4">
              <SubLabel className="mb-1">Notes</SubLabel>
              <p className="text-sm leading-6 text-pretty">{toStr(entry.notes)}</p>
            </div>
          )}

          {hasLinks && (
            <div className="mt-4">
              <SubLabel className="mb-2">Links</SubLabel>
              <ul role="list" className="flex flex-wrap gap-2">
                {links.map((href, i) => (
                  <li key={i}>
                    <LinkChip href={href} />
                  </li>
                ))}
              </ul>
            </div>
          )}

          {entry.less_common_fields &&
            Object.keys(entry.less_common_fields).length > 0 && (
              <div className="mt-4">
                <SubLabel className="mb-2">Other fields</SubLabel>
                <dl className="grid sm:grid-cols-2 gap-x-8 gap-y-2 text-sm">
                  {Object.entries(entry.less_common_fields).map(([k, v]) => (
                    <div key={k}>
                      <dt className="text-faint font-mono text-[0.6875rem]">
                        {k}
                      </dt>
                      <dd className="text-fg">{toStr(v)}</dd>
                    </div>
                  ))}
                </dl>
              </div>
            )}
        </div>
      )}
    </li>
  );
}
