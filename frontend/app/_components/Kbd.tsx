const SIZES = {
  // Footer hints inside the command palette.
  sm: "h-4 min-w-4 px-1 bg-surface-2 text-fg/80 normal-case",
  // Shortcut badges on triggers and dialog headers.
  md: "h-6 min-w-6 px-1.5 text-[0.625rem] text-muted",
};

export function Kbd({
  size = "md",
  children,
}: {
  size?: keyof typeof SIZES;
  children: React.ReactNode;
}) {
  return (
    <kbd
      className={`inline-flex items-center justify-center rounded border hairline font-mono ${SIZES[size]}`}
    >
      {children}
    </kbd>
  );
}
