// Danger-toned shell for error messages. Text color is up to the call site:
// simple boxes set text-danger themselves; richer ones color their children.
export function DangerBox({
  className = "",
  role,
  children,
}: {
  className?: string;
  role?: string;
  children: React.ReactNode;
}) {
  return (
    <div role={role} className={`border border-danger/40 bg-danger/5 ${className}`}>
      {children}
    </div>
  );
}
