type Props = {
  name: string;
  /** Fixed pixel size. Ignored when `fill` is true. */
  size?: number;
  /** Absolutely fill the nearest positioned parent. */
  fill?: boolean;
};

function initials(name: string): string {
  const cleaned = name.replace(/^[^\p{L}\p{N}]+/u, "").trim();
  const parts = cleaned.split(/\s+/).filter(Boolean);
  if (parts.length === 0) return "·";
  if (parts.length === 1) return parts[0].slice(0, 2).toUpperCase();
  return (parts[0][0] + parts[parts.length - 1][0]).toUpperCase();
}

export function Monogram({ name, size = 44, fill }: Props) {
  const chars = initials(name);

  if (fill) {
    return (
      <div
        aria-hidden
        className="absolute inset-0 grid place-items-center bg-surface-2"
      >
        <span className="font-mono font-medium tracking-tight text-5xl sm:text-6xl select-none text-muted">
          {chars}
        </span>
      </div>
    );
  }

  // Roughly proportional inner type; readable from 24px up.
  const fontSize = Math.max(10, Math.round(size * 0.26));
  return (
    <div
      aria-hidden
      className="grid place-items-center rounded-md shrink-0 border hairline bg-surface-2 text-muted font-mono font-medium tracking-wider select-none"
      style={{ width: size, height: size, fontSize }}
    >
      {chars}
    </div>
  );
}
