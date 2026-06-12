/** Mono uppercase section heading with an optional count badge. */
export function SectionHeading({
  children,
  count,
  className = "",
}: {
  children: React.ReactNode;
  count?: number;
  className?: string;
}) {
  return (
    <h2
      className={`font-mono text-[0.6875rem] uppercase tracking-[0.18em] text-muted ${className}`}
    >
      {children}
      {count !== undefined && (
        <span className="ml-2 text-faint tabular-nums">{count}</span>
      )}
    </h2>
  );
}
