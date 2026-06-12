import type { Tracker } from "@/lib/types";
import { isSafeUrl } from "@/lib/format";

/**
 * Tells the reader when the data on a tracker page is stale, partial, or
 * absent — and why — instead of silently rendering an empty list.
 */
export function ParseStateNotice({ tracker }: { tracker: Tracker }) {
  const notices: React.ReactNode[] = [];

  if (tracker.missing_from_hub) {
    notices.push(
      <Notice key="missing" tone="warn">
        The hub sheet no longer lists this tracker. Its data is retained but
        will not refresh
        {tracker.last_seen_at && (
          <>
            {" "}
            (last seen <Time iso={tracker.last_seen_at} />)
          </>
        )}
        .
      </Notice>
    );
  }

  if (tracker.parse_status === "failed") {
    notices.push(
      <Notice key="failed" tone="danger">
        The last parse of this tracker failed
        {tracker.last_parsed_at && (
          <>
            {" "}
            on <Time iso={tracker.last_parsed_at} />
          </>
        )}
        ; entries below may be stale or incomplete.
        {tracker.last_parse_error && (
          <code className="block mt-1.5 font-mono text-[0.6875rem] whitespace-pre-wrap break-all opacity-80">
            {tracker.last_parse_error}
          </code>
        )}
      </Notice>
    );
  } else if (
    tracker.parse_status === "never" &&
    tracker.resource_type === "spreadsheet"
  ) {
    notices.push(
      <Notice key="never" tone="warn">
        This tracker has not been parsed successfully yet — no entries to show.
      </Notice>
    );
  } else if (tracker.parse_status === "unsupported") {
    notices.push(
      <Notice key="unsupported" tone="muted">
        The hub links this tracker to a {tracker.resource_type || "resource"}{" "}
        rather than a spreadsheet, so entries cannot be parsed.
        {isSafeUrl(tracker.url) && (
          <>
            {" "}
            <a
              href={tracker.url}
              target="_blank"
              rel="noopener noreferrer"
              className="underline decoration-1 underline-offset-4 hover:text-fg"
            >
              Open the source directly ↗
            </a>
          </>
        )}
      </Notice>
    );
  }

  if (notices.length === 0) return null;
  return <div className="mb-6 space-y-2">{notices}</div>;
}

function Notice({
  tone,
  children,
}: {
  tone: "danger" | "warn" | "muted";
  children: React.ReactNode;
}) {
  const classes =
    tone === "danger"
      ? "border-danger/40 bg-danger/5 text-danger"
      : tone === "warn"
        ? "border-warning/40 bg-warning/5 text-fg"
        : "border-line bg-surface text-muted";
  return (
    <p role="status" className={`border rounded-lg px-4 py-3 text-[0.8125rem] ${classes}`}>
      {children}
    </p>
  );
}

function Time({ iso }: { iso: string }) {
  let label = iso;
  try {
    label = new Date(iso).toLocaleString(undefined, {
      dateStyle: "medium",
      timeStyle: "short",
    });
  } catch {}
  return (
    <time dateTime={iso} className="font-mono text-[0.75rem]">
      {label}
    </time>
  );
}
