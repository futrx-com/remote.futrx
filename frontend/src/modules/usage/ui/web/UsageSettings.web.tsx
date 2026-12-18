import { useUsageRangeFormat } from "@/modules/usage/hooks/useUsageRangeFormat.ts";
import { useUsageFormat } from "@/core/hooks/useUsageFormat.ts";
import { USAGE_RANGE_PRESETS } from "@/modules/usage/constants/usage.ts";
import type { UsageGroupBy } from "@/modules/usage/models/usage.ts";
import type { UsageDashboard } from "@/modules/usage/hooks/useUsageDashboard.ts";

import { AlertCircle, Loader, RotateCcw } from "@/core/ui/web/icons.web.tsx";
import { PlanQuotaSection } from "@/modules/usage/ui/web/PlanQuotaSection.web.tsx";
import { UsageBarChart } from "@/modules/usage/ui/web/UsageBarChart.web.tsx";
import {
  UsageGroupTable,
  UsageRecordsTable,
} from "@/modules/usage/ui/web/UsageTables.web.tsx";

const GROUP_OPTIONS: Array<{ id: UsageGroupBy; label: string }> = [
  { id: "project", label: "Project" },
  { id: "user", label: "User" },
  { id: "provider", label: "Provider" },
  { id: "model", label: "Model" },
  { id: "day", label: "Day" },
];

export function UsageSettings({
  dashboard,
  isAdmin,
  onRebuild,
  rebuilding,
  rebuildMessage,
}: {
  dashboard: UsageDashboard;
  isAdmin: boolean;
  onRebuild: () => Promise<void>;
  rebuilding: boolean;
  rebuildMessage: string | null;
}) {
  const { usageRangeService } = useUsageRangeFormat();
  const { usageFormatService } = useUsageFormat();

  const { summary, range, groupBy, drillDown } = dashboard;
  const labels = usageRangeService.labels(range);
  const totals = summary?.totals;

  if (dashboard.loading && !summary) {
    return (
      <div className="rounded-card border border-line bg-surface px-4 py-12 flex items-center justify-center gap-2 text-[13px] text-ink-300">
        <Loader className="w-4 h-4 animate-spin" /> Loading usage…
      </div>
    );
  }

  return (
    <div className="space-y-5">
      <PlanQuotaSection />
      <section className="rounded-card border border-line bg-surface overflow-hidden">
        <header className="flex flex-wrap items-start gap-3 border-b border-line px-5 py-4">
          <div className="min-w-0 flex-1">
            <h2 className="text-[15px] font-semibold text-ink-50">
              Usage history
            </h2>
            <p className="mt-1 text-[12.5px] text-ink-300">
              Explore recorded activity from {labels.fromDate} to{" "}
              {labels.toDate} (UTC)
            </p>
          </div>
          <button
            type="button"
            onClick={() => void dashboard.refresh()}
            disabled={dashboard.refreshing}
            className="h-10 px-3 rounded-md inline-flex items-center gap-2 text-[12.5px] text-ink-200
                   hover:text-ink-50 hover:bg-tint-strong disabled:opacity-60"
          >
            <RotateCcw
              className={`w-3.5 h-3.5 ${dashboard.refreshing ? "animate-spin" : ""}`}
            />
            Refresh
          </button>
        </header>

        <div className="space-y-3 px-5 py-4">
          <div className="flex flex-wrap items-center gap-2">
            <span className="mr-1 text-[11px] font-semibold uppercase tracking-wide text-ink-400">
              Period
            </span>
            <div className="inline-flex flex-wrap rounded-lg border border-line bg-inset p-1">
              {USAGE_RANGE_PRESETS.map(({ id, label }) => (
                <button
                  key={id}
                  type="button"
                  onClick={() => dashboard.setPreset(id)}
                  aria-pressed={range.preset === id}
                  className={`h-10 px-3 rounded-md text-[12.5px] font-medium transition-colors ${
                    range.preset === id
                      ? "bg-surface text-ink-50 shadow-sm"
                      : "text-ink-300 hover:text-ink-100"
                  }`}
                >
                  {label}
                </button>
              ))}
            </div>

            {range.preset === "custom" && (
              <div className="flex flex-wrap items-center gap-2 text-[12.5px] text-ink-300">
                <input
                  type="date"
                  value={labels.fromDate}
                  onChange={(event) =>
                    dashboard.setCustomRange(
                      (event.currentTarget as HTMLInputElement).value,
                      labels.toDate,
                    )
                  }
                  aria-label="Usage range start"
                  className="h-10 px-2 rounded-md bg-inset border border-line text-ink-100 outline-none focus:border-accent-blue/60"
                />
                <span>to</span>
                <input
                  type="date"
                  value={labels.toDate}
                  onChange={(event) =>
                    dashboard.setCustomRange(
                      labels.fromDate,
                      (event.currentTarget as HTMLInputElement).value,
                    )
                  }
                  aria-label="Usage range end"
                  className="h-10 px-2 rounded-md bg-inset border border-line text-ink-100 outline-none focus:border-accent-blue/60"
                />
              </div>
            )}
          </div>

          <div className="flex flex-wrap items-center gap-2">
            <span className="mr-1 text-[11px] font-semibold uppercase tracking-wide text-ink-400">
              Group by
            </span>
            {GROUP_OPTIONS.map(({ id, label }) => (
              <button
                key={id}
                type="button"
                onClick={() => dashboard.setGroupBy(id)}
                aria-pressed={groupBy === id}
                className={`h-9 px-3 rounded-full border text-[12.5px] transition-colors ${
                  groupBy === id
                    ? "border-accent-blue/35 bg-accent-blue/[0.1] text-ink-50"
                    : "border-line text-ink-300 hover:text-ink-100 hover:bg-tint"
                }`}
              >
                {label}
              </button>
            ))}
          </div>
        </div>
        {dashboard.error && (
          <div
            className="mx-5 rounded-lg border border-accent-red/25 bg-accent-red/[0.06] p-3
                      flex items-start gap-2.5 text-[13px] text-accent-red"
          >
            <AlertCircle className="w-4 h-4 mt-0.5 flex-none" />
            <span>Could not load usage: {dashboard.error}</span>
          </div>
        )}

        <div className="grid grid-cols-[repeat(auto-fit,minmax(min(100%,13rem),1fr))] gap-px border-y border-line bg-line">
          <KpiTile
            label="Total tokens"
            value={usageFormatService.tokens(totals?.totalTokens ?? 0)}
            detail="Across the selected period"
            featured
          />
          <KpiTile
            label="Runs"
            value={String(totals?.runs ?? 0)}
            detail="Recorded completions"
          />
          <KpiTile
            label="Active projects"
            value={String(summary?.projects ?? 0)}
            detail="With recorded usage"
          />
        </div>

        <UsageBarChart daily={summary?.daily ?? []} />

        <UsageGroupTable
          groups={summary?.groups ?? []}
          groupBy={groupBy}
          onDrillDown={(group) =>
            void dashboard.openDrillDown(group.key, group.label)
          }
        />

        {drillDown && (
          <UsageRecordsTable
            label={drillDown.label}
            records={drillDown.records}
            loading={drillDown.loading}
            error={drillDown.error}
            hasMore={drillDown.hasMore}
            onClose={dashboard.closeDrillDown}
            onLoadMore={() => void dashboard.loadMoreDrillDown()}
          />
        )}
      </section>

      {isAdmin && (
        <section className="rounded-card border border-line bg-surface px-4 py-3">
          <div className="text-[14.5px] font-semibold text-ink-50">
            Ledger maintenance
          </div>
          <p className="mt-1 text-[12.5px] text-ink-300 leading-relaxed">
            Rebuild re-derives every usage record from the stored chat event
            logs. It is safe to run repeatedly and is how an existing install
            backfills history recorded before this page existed.
          </p>
          <div className="mt-3 flex items-center gap-3">
            <button
              type="button"
              onClick={() => void onRebuild()}
              disabled={rebuilding}
              className="h-9 px-3 rounded-md bg-tint-strong hover:bg-tint-active text-[13px]
                     text-ink-100 disabled:opacity-60"
            >
              {rebuilding ? "Rebuilding…" : "Rebuild usage ledger"}
            </button>
            {rebuildMessage && (
              <span className="text-[12.5px] text-ink-300">
                {rebuildMessage}
              </span>
            )}
          </div>
        </section>
      )}
    </div>
  );
}

function KpiTile({
  label,
  value,
  detail,
  featured = false,
}: {
  label: string;
  value: string;
  detail: string;
  featured?: boolean;
}) {
  return (
    <div className={`min-w-0 px-5 py-4 ${featured ? "bg-app" : "bg-surface"}`}>
      <div className="text-[11.5px] font-medium uppercase tracking-wide text-ink-400">
        {label}
      </div>
      <div className="mt-2 text-[28px] font-semibold leading-none tracking-tight text-ink-50 tabular-nums">
        {value}
      </div>
      <div className="mt-2 text-[12px] text-ink-400">{detail}</div>
    </div>
  );
}
