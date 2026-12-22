import type { ReactNode } from "react";
import { View, ScrollView } from "react-native";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useUsageFormat } from "@/core/hooks/useUsageFormat.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type {
  UsageGroup,
  UsageGroupBy,
  UsageRecord,
} from "@/modules/usage/models/usage.ts";

const GROUP_HEADINGS: Record<UsageGroupBy, string> = {
  project: "Project",
  user: "User",
  provider: "Provider",
  model: "Model",
  day: "Day",
  chat: "Chat",
};

const head = "text-[11.5px] font-medium uppercase tracking-wide text-ink-400";

export function UsageGroupTable({
  groups,
  groupBy,
  onDrillDown,
}: {
  groups: UsageGroup[];
  groupBy: UsageGroupBy;
  onDrillDown: (group: UsageGroup) => void;
}) {
  const { plural } = useTextFormat();
  const { usageFormatService } = useUsageFormat();

  if (groups.length === 0) {
    return (
      <UsagePanel
        title={GROUP_HEADINGS[groupBy]}
        description="No usage recorded in this range."
      >
        <Span className="px-1 py-6 text-center text-[13px] text-ink-400">
          Nothing to show yet.
        </Span>
      </UsagePanel>
    );
  }

  // Drilling down asks for the raw runs of one project, so the affordance is
  // only meaningful while the table is grouped by project.
  const drillable = groupBy === "project";
  return (
    <UsagePanel
      title={`Usage by ${GROUP_HEADINGS[groupBy].toLowerCase()}`}
      description={`${groups.length} ${plural(groups.length, "row")}${
        drillable ? " · select a project to see its runs" : ""
      }`}
    >
      <Div className="flex items-center gap-2 px-2 py-2">
        <Span className={`${head} flex-1`}>{GROUP_HEADINGS[groupBy]}</Span>
        <Span className={`${head} w-14 text-right`}>Runs</Span>
        <Span className={`${head} w-20 text-right`}>Tokens</Span>
        {drillable && <Div className="w-6" />}
      </Div>
      {groups.map((group) => (
        <Button
          key={group.key || group.label}
          disabled={!drillable || !group.key}
          onClick={() => onDrillDown(group)}
          className="flex items-center gap-2 border-t border-line px-2 py-2"
        >
          <Span className="min-w-0 flex-1 text-[13px] text-ink-100">
            {group.label}
          </Span>
          <Span className="w-14 text-right font-mono text-[13px] text-ink-200">
            {group.runs}
          </Span>
          <Span className="w-20 text-right font-mono text-[13px] text-ink-50">
            {usageFormatService.tokens(group.totalTokens)}
          </Span>
          {drillable && (
            <Div className="w-6 text-ink-400">
              <Ico name="ChevronRight" className="h-4 w-4" />
            </Div>
          )}
        </Button>
      ))}
    </UsagePanel>
  );
}

export function UsageRecordsTable({
  label,
  records,
  loading,
  error,
  hasMore,
  onClose,
  onLoadMore,
}: {
  label: string;
  records: UsageRecord[];
  loading: boolean;
  error: string | null;
  hasMore: boolean;
  onClose: () => void;
  onLoadMore: () => void;
}) {
  const { plural } = useTextFormat();
  const { formatUtcDateTime } = useTimeFormat();
  const { usageFormatService } = useUsageFormat();
  const cell = "px-2 py-2 font-mono text-[12.5px]";

  return (
    <UsagePanel
      title={`Runs in ${label}`}
      description={
        error
          ? `Could not load runs: ${error}`
          : `${records.length} ${plural(records.length, "run")}${hasMore ? " (more available)" : ""}`
      }
      action={
        <Button
          onClick={onClose}
          label="Close run list"
          className="h-8 w-8 items-center justify-center rounded-md text-ink-300"
        >
          <Ico name="X" className="h-4 w-4" />
        </Button>
      }
    >
      {loading && records.length === 0 ? (
        <Div className="flex items-center justify-center gap-2 px-1 py-6 text-[13px] text-ink-300">
          <Ico name="Loader" className="h-4 w-4" />
          <Span>Loading runs…</Span>
        </Div>
      ) : records.length === 0 ? (
        <Span className="px-1 py-6 text-center text-[13px] text-ink-400">
          No runs in this range.
        </Span>
      ) : (
        <>
          <ScrollView horizontal>
            <Div style={{ minWidth: 640 }}>
              <Div className="flex">
                {[
                  "When (UTC)",
                  "Chat",
                  "User",
                  "Model",
                  "In",
                  "Out",
                  "Cache",
                ].map((title, index) => (
                  <Span
                    key={title}
                    className={`${head} px-2 py-2 ${index > 3 ? "w-16 text-right" : "w-32"}`}
                  >
                    {title}
                  </Span>
                ))}
              </Div>
              {records.map((record) => (
                <Div
                  key={`${record.chatId}-${record.at}`}
                  className="flex items-start border-t border-line"
                >
                  <Span className={`${cell} w-32 text-ink-300`}>
                    {formatUtcDateTime(record.at)}
                  </Span>
                  <Span className={`${cell} w-32 text-ink-200`}>
                    {record.chatId}
                    {record.applicationId
                      ? ` app: ${record.applicationId}`
                      : record.scheduled
                        ? " scheduled"
                        : ""}
                  </Span>
                  <Span className={`${cell} w-32 font-sans text-ink-200`}>
                    {record.userEmail || "—"}
                  </Span>
                  <Span className={`${cell} w-32 font-sans text-ink-200`}>
                    {record.model || record.provider || "—"}
                  </Span>
                  <Span className={`${cell} w-16 text-right text-ink-200`}>
                    {usageFormatService.tokens(record.inputTokens)}
                  </Span>
                  <Span className={`${cell} w-16 text-right text-ink-200`}>
                    {usageFormatService.tokens(record.outputTokens)}
                  </Span>
                  <Span className={`${cell} w-16 text-right text-ink-300`}>
                    {usageFormatService.tokens(
                      record.cacheReadTokens + record.cacheWriteTokens,
                    )}
                  </Span>
                </Div>
              ))}
            </Div>
          </ScrollView>
          {hasMore && (
            <Button
              onClick={onLoadMore}
              disabled={loading}
              className="mt-2 min-h-9 items-center self-start justify-center rounded-md bg-tint-strong px-3 text-[13px] text-ink-100"
            >
              {loading ? "Loading…" : "Load more runs"}
            </Button>
          )}
        </>
      )}
    </UsagePanel>
  );
}

function UsagePanel({
  title,
  description,
  action,
  children,
}: {
  title: string;
  description: string;
  action?: ReactNode;
  children: ReactNode;
}) {
  return (
    <Div className="min-w-0 border-t border-line">
      <Div className="flex items-start gap-3 px-5 pt-4">
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[15px] font-semibold text-ink-50"
          >
            {title}
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            {description}
          </Span>
        </View>
        {action}
      </Div>
      <Div className="px-5 py-4">{children}</Div>
    </Div>
  );
}
