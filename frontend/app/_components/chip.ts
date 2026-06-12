// Shared pill/chip styling for filter chips, sheet pills, and active-filter
// links. Text size stays at the call site (it varies per surface).
const BASE = "inline-flex items-center gap-2 h-8 px-3 rounded-full border";

const STATES = {
  active: "border-accent bg-accent-soft text-fg",
  danger: "border-danger/50 bg-danger/10 text-fg",
  idle: "hairline text-muted hover:text-fg hover:bg-fg/[0.04]",
};

export function chipClass(state: keyof typeof STATES, className = "") {
  return `${BASE} ${STATES[state]} ${className}`;
}
