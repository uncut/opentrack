// Sizing, background, and typography stay at the call site; the base only
// carries what every text-ish input shares. max-sm:text-base prevents iOS
// Safari from zooming the page when the input focuses.
export function Input({
  className = "",
  ...props
}: React.InputHTMLAttributes<HTMLInputElement>) {
  return (
    <input
      className={`rounded-md border hairline outline-none focus:border-fg/30 max-sm:text-base ${className}`}
      {...props}
    />
  );
}
