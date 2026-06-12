import Link from "next/link";
import { withQuery, type SearchParams } from "@/lib/searchParams";

type Props = {
  total: number;
  limit: number;
  offset: number;
  basePath: string;
  searchParams: SearchParams;
};

export function Pager({ total, limit, offset, basePath, searchParams }: Props) {
  if (total <= limit) return null;
  const prevOffset = Math.max(0, offset - limit);
  const nextOffset = offset + limit;
  const hasPrev = offset > 0;
  const hasNext = nextOffset < total;
  const page = Math.floor(offset / limit) + 1;
  const totalPages = Math.max(1, Math.ceil(total / limit));

  return (
    <nav
      aria-label="Pagination"
      className="mt-8 flex items-center justify-between border-t hairline pt-4 text-sm"
    >
      <p className="font-mono text-[0.6875rem] text-muted tabular-nums">
        {offset + 1}–{Math.min(offset + limit, total)} of {total.toLocaleString()}
      </p>
      <div className="flex items-center gap-1">
        <PagerLink
          disabled={!hasPrev}
          href={withQuery(basePath, searchParams, { set: { offset: prevOffset } })}
        >
          ← Prev
        </PagerLink>
        <span className="px-3 font-mono text-[0.6875rem] text-muted tabular-nums max-sm:hidden">
          {page} / {totalPages}
        </span>
        <PagerLink
          disabled={!hasNext}
          href={withQuery(basePath, searchParams, { set: { offset: nextOffset } })}
        >
          Next →
        </PagerLink>
      </div>
    </nav>
  );
}

function PagerLink({
  href,
  children,
  disabled,
}: {
  href: string;
  children: React.ReactNode;
  disabled?: boolean;
}) {
  if (disabled) {
    return (
      <span className="px-3 py-1.5 text-faint cursor-not-allowed select-none">
        {children}
      </span>
    );
  }
  return (
    <Link
      href={href}
      className="px-3 py-1.5 rounded-md text-muted hover:text-fg hover:bg-fg/[0.06]"
    >
      {children}
    </Link>
  );
}
