// Pulsing placeholder block. Shape (size, radius, borders) comes from the
// call site so loading layouts can mirror their real counterparts exactly.
export function Skeleton({ className = "" }: { className?: string }) {
  return <div aria-hidden className={`bg-surface-2 animate-pulse ${className}`} />;
}
