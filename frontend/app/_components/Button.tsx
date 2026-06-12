const VARIANTS = {
  primary:
    "rounded-md bg-fg text-bg font-medium hover:opacity-90 transition-opacity disabled:opacity-40 disabled:cursor-not-allowed",
  outline:
    "rounded-md bg-surface border hairline hover:bg-fg/[0.04] disabled:opacity-40 disabled:cursor-not-allowed",
  link: "text-muted hover:text-fg underline decoration-line decoration-1 underline-offset-4",
};

type Props = React.ButtonHTMLAttributes<HTMLButtonElement> & {
  variant?: keyof typeof VARIANTS;
};

export function Button({
  variant = "primary",
  type = "button",
  className = "",
  ...props
}: Props) {
  return (
    <button
      type={type}
      className={`${VARIANTS[variant]} ${className}`}
      {...props}
    />
  );
}
