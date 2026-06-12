/** Micro heading above a detail block (Notes, Links, Other fields). */
export function SubLabel({
  className = "",
  children,
}: {
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <p
      className={`font-mono text-[0.625rem] uppercase tracking-wider text-faint ${className}`}
    >
      {children}
    </p>
  );
}
