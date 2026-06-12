import type { JobStatus } from "@/lib/types";

const STYLES: Record<JobStatus, { label: string; cls: string }> = {
  queued: {
    label: "Queued",
    cls: "text-muted border-line",
  },
  running: {
    label: "Running",
    cls: "text-warning border-warning/40",
  },
  succeeded: {
    label: "Succeeded",
    cls: "text-success border-success/40",
  },
  failed: {
    label: "Failed",
    cls: "text-danger border-danger/40",
  },
};

export function StatusPill({ status }: { status: JobStatus }) {
  const s = STYLES[status];
  return (
    <span
      className={`inline-flex items-center gap-1.5 rounded-full border px-2 py-0.5 text-[0.6875rem] font-mono uppercase tracking-wider ${s.cls}`}
    >
      <span
        aria-hidden
        className="size-1.5 rounded-full bg-current"
        style={{
          animation: status === "running" ? "pulse 1.4s ease-out infinite" : undefined,
        }}
      />
      {s.label}
    </span>
  );
}
