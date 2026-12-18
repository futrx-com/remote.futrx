import { useState } from "react";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsFields, SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { USAGE_RANGE_PRESETS } from "@/modules/usage/constants/usage";
import { useUsageDashboard } from "@/modules/usage/hooks/useUsageDashboard";
import { useUsageRebuild } from "@/modules/usage/hooks/useUsageRebuild";
import type { UsageGroupBy } from "@/modules/usage/models/usage";

const groups: { id: UsageGroupBy; label: string }[] = [
  { id: "project", label: "Project" },
  { id: "user", label: "User" },
  { id: "provider", label: "Provider" },
  { id: "model", label: "Model" },
  { id: "day", label: "Day" },
  { id: "chat", label: "Chat" },
];
const action =
  "min-h-9 justify-center rounded-md border border-line px-2.5 text-xs text-ink-100";

export function UsageSettings({ admin }: { admin: boolean }) {
  const dashboard = useUsageDashboard(admin);
  const rebuild = useUsageRebuild();
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [custom, setCustom] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [rebuilding, setRebuilding] = useState(false);
  const [message, setMessage] = useState("");
  if (!admin) return null;
  const { summary, drillDown } = dashboard;
  const peak = Math.max(
    1,
    ...(summary?.daily.map((day) => day.totalTokens) ?? []),
  );
  return (
    <Div className="gap-4">
      <SettingsPanel
        title="Usage overview"
        icon="Activity"
        description="Track token usage per project, user, provider, and model."
        actions={
          <Button
            className={action}
            disabled={dashboard.refreshing}
            onClick={() => void dashboard.refresh()}
          >
            Refresh
          </Button>
        }
      >
        <Div className="gap-3 p-3">
          <Div className="flex flex-wrap gap-2">
            {USAGE_RANGE_PRESETS.map(({ id, label }) => (
              <Button
                key={id}
                accessibilityState={{
                  selected: id === (custom ? "custom" : dashboard.range.preset),
                }}
                onClick={() => {
                  setCustom(id === "custom");
                  if (id !== "custom") dashboard.setPreset(id);
                }}
                className={`${action} ${id === (custom ? "custom" : dashboard.range.preset) ? "bg-tint-strong" : ""}`}
              >
                {label}
              </Button>
            ))}
          </Div>
          {custom && (
            <Div className="flex flex-wrap gap-2">
              <Input
                value={from}
                onChangeText={setFrom}
                accessibilityLabel="From date"
                placeholder="From YYYY-MM-DD"
                className="min-h-9 min-w-[120px] flex-1 rounded-md border border-line-strong bg-inset text-xs text-ink-100"
                style={{ paddingHorizontal: 8 }}
              />
              <Input
                value={to}
                onChangeText={setTo}
                accessibilityLabel="To date"
                placeholder="To YYYY-MM-DD"
                className="min-h-9 min-w-[120px] flex-1 rounded-md border border-line-strong bg-inset text-xs text-ink-100"
                style={{ paddingHorizontal: 8 }}
              />
              <Button
                className={action}
                disabled={
                  !/^\d{4}-\d{2}-\d{2}$/.test(from) ||
                  !/^\d{4}-\d{2}-\d{2}$/.test(to) ||
                  from > to
                }
                onClick={() => dashboard.setCustomRange(from, to)}
              >
                Apply
              </Button>
            </Div>
          )}
          {!summary && dashboard.loading && (
            <Span className="text-xs text-ink-400">Loading usage…</Span>
          )}
          {!!dashboard.error && (
            <Div accessibilityRole="alert" className="text-xs text-accent-red">
              {dashboard.error}
            </Div>
          )}
        </Div>
        {summary && (
          <SettingsFields
            fields={[
              ["Total tokens", summary.totals.totalTokens.toLocaleString()],
              ["Runs", summary.totals.runs.toLocaleString()],
              ["Active projects", summary.projects.toLocaleString()],
              ["Cost", `$${summary.totals.costUsd.toFixed(2)}`],
            ]}
          />
        )}
      </SettingsPanel>
      {summary && (
        <>
          <SettingsPanel title="Daily usage" icon="Activity">
            <Div className="flex h-28 items-end gap-0.5 p-3">
              {summary.daily.map((day) => (
                <Div
                  key={day.day}
                  accessibilityLabel={`${day.day}: ${day.totalTokens} tokens`}
                  className="min-w-0 flex-1 rounded-t-sm bg-accent-blue"
                  style={{ height: Math.max(1, (day.totalTokens / peak) * 84) }}
                />
              ))}
            </Div>
          </SettingsPanel>
          <SettingsPanel title="Usage breakdown" icon="Activity">
            <Div className="flex flex-wrap gap-2 p-3">
              {groups.map(({ id, label }) => (
                <Button
                  key={id}
                  onClick={() => dashboard.setGroupBy(id)}
                  accessibilityState={{ selected: id === dashboard.groupBy }}
                  className={`${action} ${id === dashboard.groupBy ? "bg-tint-strong" : ""}`}
                >
                  {label}
                </Button>
              ))}
            </Div>
            {summary.groups.map((group) => (
              <Button
                key={group.key}
                disabled={dashboard.groupBy !== "project" || !group.key}
                onClick={() =>
                  void dashboard.openDrillDown(group.key, group.label)
                }
                className="flex min-h-9 items-center gap-2 border-t border-line px-3 py-2 text-[13px] text-ink-100"
              >
                <Span className="min-w-0 flex-1 truncate">{group.label}</Span>
                <Span className="text-xs text-ink-300">{`${group.totalTokens.toLocaleString()} tokens · ${group.runs} runs`}</Span>
              </Button>
            ))}
          </SettingsPanel>
          {drillDown && (
            <SettingsPanel
              title={drillDown.label}
              icon="Activity"
              actions={
                <Button className={action} onClick={dashboard.closeDrillDown}>
                  Close
                </Button>
              }
            >
              <Div className="gap-2 p-3">
                {drillDown.loading && (
                  <Span className="text-xs text-ink-400">Loading runs…</Span>
                )}
                {!!drillDown.error && (
                  <Span className="text-xs text-accent-red">
                    {drillDown.error}
                  </Span>
                )}
                {drillDown.records.map((record, index) => (
                  <Span
                    key={`${record.at}-${record.chatId}-${index}`}
                    className="border-b border-line py-2 text-xs text-ink-300"
                  >
                    {[
                      new Date(record.at).toLocaleString(),
                      record.provider,
                      record.model,
                      `${(record.inputTokens + record.outputTokens).toLocaleString()} tokens`,
                    ]
                      .filter(Boolean)
                      .join(" · ")}
                  </Span>
                ))}
                {drillDown.hasMore && (
                  <Button
                    className={action}
                    disabled={drillDown.loading}
                    onClick={() => void dashboard.loadMoreDrillDown()}
                  >
                    Load more
                  </Button>
                )}
              </Div>
            </SettingsPanel>
          )}
        </>
      )}
      <SettingsPanel
        title="Ledger maintenance"
        icon="Settings"
        description="Rebuild usage records from saved conversations."
      >
        <Div className="gap-2 p-3">
          <Button
            className={`${action} self-start`}
            disabled={rebuilding}
            onClick={() => {
              if (!confirm) {
                setConfirm(true);
                return;
              }
              setConfirm(false);
              setRebuilding(true);
              setMessage("");
              void rebuild()
                .then(async (result) => {
                  setMessage(
                    `Rebuilt ${result.records} records from ${result.chats} chats.`,
                  );
                  await dashboard.refresh();
                })
                .catch((error: Error) =>
                  setMessage(`Rebuild failed: ${error.message}`),
                )
                .finally(() => setRebuilding(false));
            }}
          >
            {rebuilding
              ? "Rebuilding…"
              : confirm
                ? "Confirm rebuild"
                : "Rebuild usage ledger"}
          </Button>
          {confirm && (
            <Button
              className={`${action} self-start`}
              onClick={() => setConfirm(false)}
            >
              Cancel
            </Button>
          )}
          {!!message && (
            <Div
              accessibilityLiveRegion="polite"
              className="text-xs text-ink-300"
            >
              {message}
            </Div>
          )}
        </Div>
      </SettingsPanel>
    </Div>
  );
}
