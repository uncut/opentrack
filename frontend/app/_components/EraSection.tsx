"use client";

import { useState } from "react";
import type { Entry } from "@/lib/types";
import { isSafeUrl, toStr } from "@/lib/format";
import { Field } from "./Field";
import { LinkChip } from "./LinkChip";
import { Monogram } from "./Monogram";
import { SubLabel } from "./SubLabel";

function hashHue(name: string) {
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0;
  return h % 360;
}

export function EraSection({
  era,
  entries,
  image,
}: {
  era: string;
  entries: Entry[];
  /** Album artwork URL (our own API), shown instead of the monogram. */
  image?: string | null;
}) {
  const [open, setOpen] = useState(false);
  const hue = hashHue(era);
  const surfaceTint = `oklch(0.165 0.012 ${hue} / 0.85)`;
  const borderTint = `oklch(0.32 0.04 ${hue} / 0.7)`;

  return (
    <li
      className="rounded-xl border overflow-hidden"
      style={{
        background: surfaceTint,
        borderColor: borderTint,
      }}
    >
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className="w-full flex items-center gap-4 px-3 py-3 text-left hover:bg-fg/5"
      >
        {image ? (
          // eslint-disable-next-line @next/next/no-img-element
          <img
            src={image}
            alt=""
            width={52}
            height={52}
            loading="lazy"
            decoding="async"
            className="size-[52px] rounded-lg object-cover shrink-0 border hairline"
          />
        ) : (
          <Monogram name={era} size={52} />
        )}
        <div className="flex-1 min-w-0">
          <h3
            className="text-[0.9375rem] font-semibold truncate"
            style={{ color: `oklch(0.96 0.02 ${hue})` }}
          >
            {era}
          </h3>
          <p className="mt-0.5 text-[0.75rem] text-muted font-mono tabular-nums">
            {entries.length.toLocaleString()}{" "}
            {entries.length === 1 ? "entry" : "entries"}
          </p>
        </div>
        <Chevron open={open} />
      </button>

      {open && (
        <ul role="list" className="px-1.5 pb-2 pt-0.5">
          {entries.map((entry) => (
            <EraEntryItem key={entry.id} entry={entry} />
          ))}
        </ul>
      )}
    </li>
  );
}

function EraEntryItem({ entry }: { entry: Entry }) {
  const [open, setOpen] = useState(false);
  const name = toStr(entry.name);
  const type = toStr(entry.type);
  const quality = toStr(entry.quality);
  const leak = toStr(entry.leak_date);
  const portion = toStr(entry.portion);
  const length = toStr(entry.length);
  const links = (entry.links ?? []).filter(isSafeUrl);
  const hasLinks = links.length > 0;

  return (
    <li>
      <button
        type="button"
        onClick={() => setOpen((o) => !o)}
        aria-expanded={open}
        className={`w-full grid items-center gap-3 px-3 py-2 rounded-lg text-left ${
          open ? "bg-fg/[0.06]" : "hover:bg-fg/[0.04]"
        }`}
        style={{
          gridTemplateColumns:
            "minmax(0,2.6fr) minmax(0,1fr) minmax(0,1fr) 5.25rem 2.25rem",
        }}
      >
        <span className="truncate text-[0.875rem] font-medium">
          {name || <span className="text-faint italic">untitled</span>}
        </span>
        <span className="truncate text-muted text-[0.78125rem]">{type || ""}</span>
        <span className="truncate text-muted text-[0.78125rem]">
          {quality || ""}
        </span>
        <span className="font-mono text-[0.6875rem] text-faint tabular-nums truncate">
          {leak || ""}
        </span>
        <span className="text-right">
          {hasLinks ? (
            <span className="inline-flex items-center justify-center min-w-6 h-5 px-1.5 rounded-full font-mono text-[0.625rem] bg-accent-soft text-accent">
              {links.length}
            </span>
          ) : null}
        </span>
      </button>

      {open && (
        <div className="px-3 pb-3 pt-0.5">
          <div className="grid sm:grid-cols-2 gap-x-8 gap-y-2 text-sm">
            {portion && <Field size="sm" label="Portion" value={portion} />}
            {length && <Field size="sm" label="Length" value={length} mono />}
            {toStr(entry.file_date) && (
              <Field size="sm" label="File date" value={toStr(entry.file_date)} mono />
            )}
            {entry.row_number != null && (
              <Field size="sm" label="Row" value={String(entry.row_number)} mono />
            )}
            {entry.sheet_name && (
              <Field size="sm" label="Sheet" value={entry.sheet_name} mono />
            )}
          </div>

          {toStr(entry.notes) && (
            <div className="mt-3">
              <SubLabel className="mb-1">Notes</SubLabel>
              <p className="text-[0.8125rem] leading-6 text-fg/90 text-pretty">
                {toStr(entry.notes)}
              </p>
            </div>
          )}

          {hasLinks && (
            <ul role="list" className="mt-3 flex flex-wrap gap-1.5">
              {links.map((href, i) => (
                <li key={i}>
                  <LinkChip href={href} size="sm" />
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
    </li>
  );
}

function Chevron({ open }: { open: boolean }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.6"
      className={`size-5 text-muted shrink-0 transition-transform duration-200 ${
        open ? "rotate-180" : ""
      }`}
      aria-hidden
    >
      <path d="m6 9 6 6 6-6" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  );
}
