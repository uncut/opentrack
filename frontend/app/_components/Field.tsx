const SIZES = {
  // Compact rows inside era sections.
  sm: {
    dt: "text-[0.625rem]",
    dd: (mono?: boolean) => `text-[0.8125rem] ${mono ? "font-mono" : ""}`,
  },
  // Entry detail panels.
  md: {
    dt: "text-[0.6875rem]",
    dd: (mono?: boolean) =>
      mono ? "font-mono text-[0.8125rem]" : "text-[0.875rem]",
  },
};

/** Labelled value inside a definition-list grid; em dash when empty. */
export function Field({
  label,
  value,
  mono,
  size = "md",
}: {
  label: string;
  value?: string;
  mono?: boolean;
  size?: keyof typeof SIZES;
}) {
  const s = SIZES[size];
  return (
    <div>
      <dt className={`text-faint font-mono uppercase tracking-wider ${s.dt}`}>
        {label}
      </dt>
      <dd className={`text-fg ${s.dd(mono)}`}>
        {value || <span className="text-faint">—</span>}
      </dd>
    </div>
  );
}
