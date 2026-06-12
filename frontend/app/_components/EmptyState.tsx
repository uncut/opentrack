// Bordered placeholder box for empty/loading states. Radius, padding, and
// text size vary per page, so they come from the call site.
export function EmptyState({
  className = "",
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div className={`border hairline text-center text-muted ${className}`}>
      {children}
    </div>
  );
}
