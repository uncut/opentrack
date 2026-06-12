import { api } from "@/lib/api";
import { num } from "@/lib/format";
import { SITE_NAME } from "@/lib/site";
import { StatCell, StatGrid } from "@/app/_components/StatCell";

export const dynamic = "force-dynamic";

const STATS_DESCRIPTION =
  "Catalog totals: trackers, sheets, entries, and parse health.";

export const metadata = {
  title: "Stats",
  description: STATS_DESCRIPTION,
  openGraph: {
    type: "website",
    siteName: SITE_NAME,
    title: "Stats",
    description: STATS_DESCRIPTION,
    url: "/stats",
  },
  twitter: { card: "summary", title: "Stats", description: STATS_DESCRIPTION },
};

export default async function StatsPage() {
  const stats = await api.stats();
  const trackers = num(stats.trackers);
  const sheets = num(stats.sheets);
  const entries = num(stats.entries);
  const parseErrors = num(stats.parse_errors);
  const failedTrackers = num(stats.failed_trackers);
  const neverParsed = num(stats.never_parsed);
  const missingFromHub = num(stats.missing_from_hub);

  return (
    <div className="mx-auto max-w-4xl px-4 sm:px-6 pt-5 pb-12">
      <StatGrid>
        <Cell label="Trackers" value={trackers} />
        <Cell label="Sheets" value={sheets} />
        <Cell label="Entries" value={entries} />
        <Cell
          label="Parse errors"
          value={parseErrors}
          tone={parseErrors > 0 ? "warning" : "neutral"}
        />
        <Cell
          label="Failed trackers"
          value={failedTrackers}
          tone={failedTrackers > 0 ? "warning" : "neutral"}
        />
        <Cell
          label="Never parsed"
          value={neverParsed}
          tone={neverParsed > 0 ? "warning" : "neutral"}
        />
        <Cell
          label="Gone from hub"
          value={missingFromHub}
          tone={missingFromHub > 0 ? "warning" : "neutral"}
        />
      </StatGrid>
    </div>
  );
}

function Cell({
  label,
  value,
  tone = "neutral",
}: {
  label: string;
  value: number;
  tone?: "neutral" | "warning";
}) {
  return (
    <StatCell label={label}>
      <dd
        className={`mt-1 font-mono text-2xl tabular-nums tracking-tight ${
          tone === "warning" && value > 0 ? "text-warning" : ""
        }`}
      >
        {value.toLocaleString()}
      </dd>
    </StatCell>
  );
}
