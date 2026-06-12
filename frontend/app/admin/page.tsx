"use client";

import { useCallback, useEffect, useState } from "react";
import Link from "next/link";
import { ApiError, api } from "@/lib/api";
import type { Job, JobStatus, ParseError } from "@/lib/types";
import { Button } from "@/app/_components/Button";
import { DangerBox } from "@/app/_components/DangerBox";
import { EmptyState } from "@/app/_components/EmptyState";
import { Input } from "@/app/_components/Input";
import { SectionHeading } from "@/app/_components/SectionHeading";
import { StatusPill } from "@/app/_components/StatusPill";

const TOKEN_KEY = "tracker.adminToken";
const POLL_MS = 3000;

export default function AdminPage() {
  const [token, setToken] = useState<string>("");
  const [tokenLocked, setTokenLocked] = useState(false);
  const [verifying, setVerifying] = useState(false);
  const [jobs, setJobs] = useState<Job[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState<"global" | "tracker" | null>(null);
  const [trackerIdInput, setTrackerIdInput] = useState("");
  const [toast, setToast] = useState<{ kind: "ok" | "err"; msg: string } | null>(
    null
  );

  useEffect(() => {
    const stored = window.localStorage.getItem(TOKEN_KEY);
    if (stored) {
      setToken(stored);
      setTokenLocked(true);
    }
  }, []);

  const loadJobs = useCallback(
    async (signal?: AbortSignal) => {
      if (!tokenLocked || !token) return;
      try {
        const res = await api.admin.jobs(token, { limit: 25 });
        if (signal?.aborted) return;
        setJobs(res.items);
        setError(null);
      } catch (e) {
        if (signal?.aborted) return;
        if (e instanceof ApiError && e.status === 401) {
          setError("Invalid token. Re-enter and save.");
          setTokenLocked(false);
          window.localStorage.removeItem(TOKEN_KEY);
        } else {
          setError(e instanceof Error ? e.message : "Failed to load jobs");
        }
      }
    },
    [token, tokenLocked]
  );

  useEffect(() => {
    if (!tokenLocked || !token) return;
    const ac = new AbortController();
    loadJobs(ac.signal);
    const id = window.setInterval(() => loadJobs(ac.signal), POLL_MS);
    return () => {
      ac.abort();
      window.clearInterval(id);
    };
  }, [loadJobs, token, tokenLocked]);

  // The token is verified against the API before anything unlocks — saving a
  // wrong token must not reveal the admin surface, even briefly.
  async function saveToken(e: React.FormEvent) {
    e.preventDefault();
    const candidate = token.trim();
    if (!candidate || verifying) return;
    setVerifying(true);
    try {
      await api.admin.jobs(candidate, { limit: 1 });
      window.localStorage.setItem(TOKEN_KEY, candidate);
      setTokenLocked(true);
      setError(null);
    } catch (err) {
      if (err instanceof ApiError && err.status === 401) {
        setError("Invalid token.");
      } else {
        setError(err instanceof Error ? err.message : "Could not verify token");
      }
    } finally {
      setVerifying(false);
    }
  }

  function clearToken() {
    window.localStorage.removeItem(TOKEN_KEY);
    setToken("");
    setTokenLocked(false);
    setJobs(null);
  }

  async function triggerGlobal() {
    if (busy) return;
    setBusy("global");
    try {
      const job = await api.admin.refreshGlobal(token);
      flash("ok", `Global refresh queued · job #${job.id}`);
      await loadJobs();
    } catch (e) {
      flash("err", e instanceof Error ? e.message : "Refresh failed");
    } finally {
      setBusy(null);
    }
  }

  async function triggerTracker() {
    const id = parseInt(trackerIdInput, 10);
    if (Number.isNaN(id)) {
      flash("err", "Enter a numeric tracker id");
      return;
    }
    setBusy("tracker");
    try {
      const job = await api.admin.refreshTracker(token, id);
      flash("ok", `Tracker #${id} refresh queued · job #${job.id}`);
      await loadJobs();
    } catch (e) {
      flash("err", e instanceof Error ? e.message : "Refresh failed");
    } finally {
      setBusy(null);
    }
  }

  function flash(kind: "ok" | "err", msg: string) {
    setToast({ kind, msg });
    window.setTimeout(() => setToast(null), 4000);
  }

  // Nothing on this page renders without a verified token — no jobs, no
  // parse problems, no controls. Just the lock screen.
  if (!tokenLocked) {
    return (
      <div className="mx-auto max-w-5xl px-4 sm:px-6 pt-5 pb-12">
        <section className="border hairline rounded-lg p-4 bg-surface">
          <form onSubmit={saveToken} className="grid gap-2">
            <label
              htmlFor="token"
              className="font-mono text-[0.6875rem] uppercase tracking-wider text-muted"
            >
              Admin bearer token
            </label>
            <div className="flex gap-2">
              <Input
                id="token"
                name="token"
                type="password"
                autoComplete="off"
                value={token}
                onChange={(e) => setToken(e.target.value)}
                placeholder="dev-admin-key"
                className="flex-1 h-10 px-3 bg-bg font-mono text-[0.8125rem]"
              />
              <Button
                type="submit"
                disabled={!token.trim() || verifying}
                className="h-10 px-5 text-[0.8125rem]"
              >
                {verifying ? "Checking…" : "Unlock"}
              </Button>
            </div>
            {error && <p className="text-[0.8125rem] text-danger">{error}</p>}
          </form>
        </section>
      </div>
    );
  }

  return (
    <div className="mx-auto max-w-5xl px-4 sm:px-6 pt-5 pb-12">
      <section className="mb-6 flex flex-wrap items-center gap-2">
        <Button
          onClick={triggerGlobal}
          disabled={busy !== null}
          className="h-9 px-4 text-[0.78125rem]"
        >
          {busy === "global" ? "Queuing…" : "Refresh all"}
        </Button>
        <div className="flex items-center gap-1.5">
          <Input
            type="number"
            name="trackerId"
            aria-label="Tracker id"
            inputMode="numeric"
            min={1}
            value={trackerIdInput}
            onChange={(e) => setTrackerIdInput(e.target.value)}
            placeholder="tracker id"
            className="h-9 w-32 px-3 bg-surface font-mono text-[0.78125rem]"
          />
          <Button
            variant="outline"
            onClick={triggerTracker}
            disabled={busy !== null || !trackerIdInput}
            className="h-9 px-3 text-[0.78125rem]"
          >
            {busy === "tracker" ? "Queuing…" : "Refresh one"}
          </Button>
        </div>
        <Button
          variant="link"
          onClick={clearToken}
          className="ml-auto text-[0.75rem]"
        >
          Forget token
        </Button>
      </section>

      {toast && (
        <div
          role="status"
          className={`mb-6 px-4 py-3 rounded-md border text-[0.8125rem] ${
            toast.kind === "ok"
              ? "border-success/40 text-success bg-success/5"
              : "border-danger/40 text-danger bg-danger/5"
          }`}
        >
          {toast.msg}
        </div>
      )}

      <section>
        <header className="flex items-baseline justify-between mb-3">
          <SectionHeading count={jobs?.length}>Recent jobs</SectionHeading>
          <p className="font-mono text-[0.6875rem] text-faint flex items-center gap-2">
            <span
              aria-hidden
              className="size-1.5 rounded-full bg-success animate-pulse"
            />
            polling
          </p>
        </header>

        {error ? (
          <DangerBox className="rounded-lg p-5 text-danger text-sm">
            {error}
          </DangerBox>
        ) : jobs === null ? (
          <EmptyState className="rounded-lg p-10 text-sm">Loading…</EmptyState>
        ) : jobs.length === 0 ? (
          <EmptyState className="rounded-lg p-10 text-sm">
            No jobs yet. Queue one above.
          </EmptyState>
        ) : (
          <JobsTable jobs={jobs} />
        )}
      </section>

      <ParseErrorsSection token={token} />
    </div>
  );
}

// Current parse problems: trackers whose last parse failed plus hub rows
// that were skipped, with reasons. Admin-only, like everything on this page.
function ParseErrorsSection({ token }: { token: string }) {
  const [errors, setErrors] = useState<ParseError[] | null>(null);
  const [total, setTotal] = useState(0);
  const [loadError, setLoadError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    async function load() {
      try {
        const res = await api.admin.parseErrors(token, { limit: 100 });
        if (cancelled) return;
        setErrors(res.items);
        setTotal(res.total);
        setLoadError(null);
      } catch (e) {
        if (cancelled) return;
        setLoadError(
          e instanceof Error ? e.message : "Failed to load parse errors"
        );
      }
    }
    load();
    const id = window.setInterval(load, 15_000);
    return () => {
      cancelled = true;
      window.clearInterval(id);
    };
  }, [token]);

  return (
    <section className="mt-10">
      <header className="flex items-baseline justify-between mb-3">
        <SectionHeading count={errors ? total : undefined}>
          Parse problems
        </SectionHeading>
      </header>

      {loadError ? (
        <DangerBox className="rounded-lg p-5 text-danger text-sm">
          {loadError}
        </DangerBox>
      ) : errors === null ? (
        <EmptyState className="rounded-lg p-10 text-sm">Loading…</EmptyState>
      ) : errors.length === 0 ? (
        <EmptyState className="rounded-lg p-10 text-sm">
          Nothing is failing to parse right now.
        </EmptyState>
      ) : (
        <ul role="list" className="space-y-px">
          {errors.map((e) => (
            <li
              key={e.id}
              className="px-3 py-2.5 rounded-md hover:bg-fg/[0.04] text-sm"
            >
              <div className="flex items-baseline gap-2 flex-wrap">
                {e.tracker_id ? (
                  <Link
                    href={`/trackers/${e.tracker_id}`}
                    className="font-medium hover:underline underline-offset-4"
                  >
                    {e.tracker_name || `Tracker #${e.tracker_id}`}
                  </Link>
                ) : (
                  <span className="font-medium">
                    {e.tracker_name || "(hub row)"}
                  </span>
                )}
                <span className="font-mono text-[0.625rem] uppercase tracking-wider text-faint">
                  {parseErrorLabel(e)}
                </span>
              </div>
              <code
                className={`block mt-1 font-mono text-[0.6875rem] whitespace-pre-wrap break-all ${
                  e.error_type === "zero_entry_sheet"
                    ? "text-warning/90"
                    : "text-danger/90"
                }`}
              >
                {e.error}
              </code>
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}

function JobsTable({ jobs }: { jobs: Job[] }) {
  return (
    <div>
      <div
        className="grid items-center gap-3 px-3 pb-2 text-[0.625rem] font-mono uppercase tracking-wider text-faint"
        style={{ gridTemplateColumns: GRID }}
      >
        <span className="text-right">Job</span>
        <span>Scope</span>
        <span>Status</span>
        <span>Requested</span>
        <span>Duration</span>
        <span>Detail</span>
      </div>
      <ul role="list" className="space-y-px">
        {jobs.map((j) => (
          <li
            key={j.id}
            className="grid items-center gap-3 px-3 py-2 rounded-md hover:bg-fg/[0.04] text-sm"
            style={{ gridTemplateColumns: GRID }}
          >
            <span className="font-mono text-[0.6875rem] text-faint text-right tabular-nums">
              #{j.id}
            </span>
            <span className="font-mono text-[0.75rem]">
              {j.scope}
              {j.scope === "tracker" && j.tracker_id != null
                ? ` #${j.tracker_id}`
                : ""}
            </span>
            <StatusPill status={j.status as JobStatus} />
            <span className="font-mono text-[0.6875rem] text-muted tabular-nums">
              {formatTime(j.requested_at)}
            </span>
            <span className="font-mono text-[0.6875rem] text-muted tabular-nums">
              {formatDuration(j)}
            </span>
            <span className="truncate text-muted text-[0.75rem]">
              {j.status === "failed" && j.error ? (
                <span className="text-danger" title={j.error}>
                  {j.error}
                </span>
              ) : (
                "—"
              )}
            </span>
          </li>
        ))}
      </ul>
    </div>
  );
}

const GRID = "3.5rem 7rem 7rem 8rem 5rem minmax(0,1fr)";

function parseErrorLabel(e: ParseError): string {
  switch (e.error_type) {
    case "zero_entry_sheet":
      return "0 entries — review";
    case "hub_row_skipped":
      return "hub row skipped";
    default:
      return e.source === "hub" ? "hub row skipped" : e.error_type;
  }
}

function formatTime(iso: string) {
  try {
    const d = new Date(iso);
    return d.toLocaleTimeString(undefined, {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
  } catch {
    return iso;
  }
}

function formatDuration(j: Job) {
  if (!j.started_at) return "—";
  const start = new Date(j.started_at).getTime();
  const end = j.finished_at ? new Date(j.finished_at).getTime() : Date.now();
  const ms = Math.max(0, end - start);
  if (ms < 1000) return `${ms}ms`;
  if (ms < 60_000) return `${(ms / 1000).toFixed(1)}s`;
  return `${Math.floor(ms / 60_000)}m${Math.floor((ms % 60_000) / 1000)}s`;
}
