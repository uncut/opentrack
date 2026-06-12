import Link from "next/link";
import type { Sheet } from "@/lib/types";
import { num } from "@/lib/format";
import { withQuery, type SearchParams } from "@/lib/searchParams";
import { chipClass } from "./chip";
import { SectionHeading } from "./SectionHeading";

type Props = {
  sheets: Sheet[];
  active: string | null;
  basePath: string;
  searchParams: SearchParams;
};

function hrefFor(basePath: string, searchParams: SearchParams, sheet: string | null) {
  return withQuery(basePath, searchParams, {
    drop: ["sheet", "offset"],
    set: sheet ? { sheet } : undefined,
  });
}

export function SheetPills({ sheets, active, basePath, searchParams }: Props) {
  if (sheets.length <= 1) return null;
  const total = sheets.reduce((acc, s) => acc + num(s.entry_count), 0);

  return (
    <div className="mb-5">
      <div className="flex items-center gap-3 mb-2">
        <SectionHeading count={sheets.length}>Sheets</SectionHeading>
      </div>
      <ul role="list" className="flex flex-wrap gap-1.5">
        <li>
          <Pill
            href={hrefFor(basePath, searchParams, null)}
            label="All"
            count={total}
            active={active === null}
          />
        </li>
        {sheets.map((s) => (
          <li key={s.id}>
            <Pill
              href={hrefFor(basePath, searchParams, s.name)}
              label={s.name}
              count={num(s.entry_count)}
              active={active === s.name}
            />
          </li>
        ))}
      </ul>
    </div>
  );
}

function Pill({
  href,
  label,
  count,
  active,
}: {
  href: string;
  label: string;
  count: number;
  active: boolean;
}) {
  return (
    <Link
      href={href}
      scroll={false}
      className={chipClass(active ? "active" : "idle", "text-[0.78125rem]")}
    >
      <span className="font-mono truncate max-w-[28ch]">{label}</span>
      {count > 0 && (
        <span
          className={`font-mono text-[0.625rem] tabular-nums ${
            active ? "text-accent" : "text-faint"
          }`}
        >
          {count.toLocaleString()}
        </span>
      )}
    </Link>
  );
}
