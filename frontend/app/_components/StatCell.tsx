// Stats-page tile grid, shared by the page and its loading skeleton.
export function StatGrid({ children }: { children: React.ReactNode }) {
  return (
    <dl className="grid grid-cols-2 sm:grid-cols-4 border hairline rounded-lg overflow-hidden bg-line/40 gap-px">
      {children}
    </dl>
  );
}

/** One tile: label on top, caller-supplied <dd> (value or skeleton) below. */
export function StatCell({
  label,
  children,
}: {
  label: string;
  children: React.ReactNode;
}) {
  return (
    <div className="bg-surface px-5 py-5">
      <dt className="font-mono text-[0.625rem] uppercase tracking-wider text-faint truncate">
        {label}
      </dt>
      {children}
    </div>
  );
}
