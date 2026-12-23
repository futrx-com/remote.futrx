import { View } from "react-native";
import { useState } from "react";
import { useUsageFormat } from "@/core/hooks/useUsageFormat.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { USAGE_RANGE_PRESETS } from "@/modules/usage/constants/usage.ts";
import type { UsageDashboard } from "@/modules/usage/hooks/useUsageDashboard.ts";
import { useUsageRangeFormat } from "@/modules/usage/hooks/useUsageRangeFormat.ts";
import type { UsageGroupBy } from "@/modules/usage/models/usage.ts";
import { PlanQuotaSection } from "@/modules/usage/ui/mobile/PlanQuotaSection.tsx";
import { UsageBarChart } from "@/modules/usage/ui/mobile/UsageBarChart.tsx";
import {
  UsageGroupTable,
  UsageRecordsTable,
} from "@/modules/usage/ui/mobile/UsageTables.tsx";

const GROUP_OPTIONS: Array<{ id: UsageGroupBy; label: string }> = [
  { id: "project", label: "Project" },
  { id: "user", label: "User" },
  { id: "provider", label: "Provider" },
  { id: "model", label: "Model" },
  { id: "day", label: "Day" },
];
const DATE = /^\d{4}-\d{2}-\d{2}$/;
const label =
  "mr-1 text-[11px] font-semibold uppercase tracking-wide text-ink-400";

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
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  // Rebuilding rewrites every record, so a phone tap needs a second tap.
  const [confirm, setConfirm] = useState(false);

  const { summary, range, groupBy, drillDown } = dashboard;
  const labels = usageRangeService.labels(range);
  const totals = summary?.totals;

  if (dashboard.loading && !summary) {
    return (
      <Div className="flex items-center justify-center gap-2 rounded-card border border-line bg-surface px-4 py-12 text-[13px] text-ink-300">
        <Ico name="Loader" className="h-4 w-4" />
        <Span>Loading usage…</Span>
      </Div>
    );
  }

  return (
    <Div className="gap-5">
      <PlanQuotaSection />
      <Div className="overflow-hidden rounded-card border border-line bg-surface">
        <Div className="flex flex-wrap items-start gap-3 border-b border-line px-5 py-4">
          <View className="min-w-0 flex-1">
            <Span
              accessibilityRole="header"
              className="text-[15px] font-semibold text-ink-50"
            >
              Usage history
            </Span>
            <Span className="mt-1 text-[12.5px] text-ink-300">
              Explore recorded activity from {labels.fromDate} to{" "}
              {labels.toDate} (UTC)
            </Span>
          </View>
          <Button
            onClick={() => void dashboard.refresh()}
            disabled={dashboard.refreshing}
            className="flex min-h-10 items-center gap-2 rounded-md px-3 text-[12.5px] text-ink-200"
          >
            <Ico name="RotateCcw" className="h-3.5 w-3.5" />
            <Span>Refresh</Span>
          </Button>
        </Div>

        <Div className="gap-3 px-5 py-4">
          <Div className="flex flex-wrap items-center gap-2">
            <Span className={label}>Period</Span>
            <Div className="flex flex-wrap rounded-lg border border-line bg-inset p-1">
              {USAGE_RANGE_PRESETS.map(({ id, label: name }) => (
                <Button
                  key={id}
                  onClick={() => dashboard.setPreset(id)}
                  accessibilityState={{ selected: range.preset === id }}
                  className={`min-h-10 justify-center rounded-md px-3 text-[12.5px] font-medium ${
                    range.preset === id
                      ? "bg-surface text-ink-50"
                      : "text-ink-300"
                  }`}
                >
                  {name}
                </Button>
              ))}
            </Div>
          </Div>

          {range.preset === "custom" && (
            <Div className="flex flex-wrap items-center gap-2">
              <Input
                value={from}
                onChangeText={setFrom}
                accessibilityLabel="Usage range start"
                placeholder={labels.fromDate || "From YYYY-MM-DD"}
                className="min-h-10 min-w-[120px] flex-1 rounded-md border border-line bg-inset text-xs text-ink-100"
                style={{ paddingHorizontal: 8 }}
              />
              <Span className="text-[12.5px] text-ink-300">to</Span>
              <Input
                value={to}
                onChangeText={setTo}
                accessibilityLabel="Usage range end"
                placeholder={labels.toDate || "To YYYY-MM-DD"}
                className="min-h-10 min-w-[120px] flex-1 rounded-md border border-line bg-inset text-xs text-ink-100"
                style={{ paddingHorizontal: 8 }}
              />
              <Button
                disabled={!DATE.test(from) || !DATE.test(to) || from > to}
                onClick={() => dashboard.setCustomRange(from, to)}
                className="min-h-10 justify-center rounded-md border border-line px-3 text-xs text-ink-100"
              >
                Apply
              </Button>
            </Div>
          )}

          <Div className="flex flex-wrap items-center gap-2">
            <Span className={label}>Group by</Span>
            {GROUP_OPTIONS.map(({ id, label: name }) => (
              <Button
                key={id}
                onClick={() => dashboard.setGroupBy(id)}
                accessibilityState={{ selected: groupBy === id }}
                className={`min-h-9 justify-center rounded-full border px-3 text-[12.5px] ${
                  groupBy === id
                    ? "border-accent-blue/35 bg-accent-blue/10 text-ink-50"
                    : "border-line text-ink-300"
                }`}
              >
                {name}
              </Button>
            ))}
          </Div>
        </Div>
        {!!dashboard.error && (
          <Div
            accessibilityRole="alert"
            className="mx-5 mb-3 flex items-start gap-2.5 rounded-lg border border-accent-red/25 bg-accent-red/[0.06] p-3 text-[13px] text-accent-red"
          >
            <Ico name="AlertCircle" className="mt-0.5 h-4 w-4" />
            <Span className="flex-1">
              Could not load usage: {dashboard.error}
            </Span>
          </Div>
        )}

        <Div className="border-y border-line">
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
        </Div>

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
      </Div>

      {isAdmin && (
        <View className="rounded-card border border-line bg-surface px-4 py-3">
          <Span className="text-[14.5px] font-semibold text-ink-50">
            Ledger maintenance
          </Span>
          <Span className="mt-1 text-[12.5px] leading-relaxed text-ink-300">
            Rebuild re-derives every usage record from the stored chat event
            logs. It is safe to run repeatedly and is how an existing install
            backfills history recorded before this page existed.
          </Span>
          <Div className="mt-3 flex flex-wrap items-center gap-3">
            <Button
              onClick={() => {
                if (!confirm) {
                  setConfirm(true);
                  return;
                }
                setConfirm(false);
                void onRebuild();
              }}
              disabled={rebuilding}
              className="min-h-9 justify-center rounded-md bg-tint-strong px-3 text-[13px] text-ink-100"
            >
              {rebuilding
                ? "Rebuilding…"
                : confirm
                  ? "Confirm rebuild"
                  : "Rebuild usage ledger"}
            </Button>
            {confirm && (
              <Button
                onClick={() => setConfirm(false)}
                className="min-h-9 justify-center rounded-md border border-line px-3 text-[13px] text-ink-200"
              >
                Cancel
              </Button>
            )}
            {!!rebuildMessage && (
              <Span
                accessibilityLiveRegion="polite"
                className="text-[12.5px] text-ink-300"
              >
                {rebuildMessage}
              </Span>
            )}
          </Div>
        </View>
      )}
    </Div>
  );
}

function KpiTile({
  label: title,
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
    <View
      className={`min-w-0 border-b border-line px-5 py-4 ${featured ? "bg-app" : "bg-surface"}`}
    >
      <Span className="text-[11.5px] font-medium uppercase tracking-wide text-ink-400">
        {title}
      </Span>
      <Span className="mt-2 text-[28px] font-semibold leading-none tracking-tight text-ink-50 tabular-nums">
        {value}
      </Span>
      <Span className="mt-2 text-xs text-ink-400">{detail}</Span>
    </View>
  );
}
