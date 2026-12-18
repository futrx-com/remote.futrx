import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useUsageFormat } from "@/core/hooks/useUsageFormat.ts";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { type ReactNode } from "react";
import type {
  UsageGroup,
  UsageGroupBy,
  UsageRecord,
} from "@/modules/usage/models/usage.ts";

import { ChevronRight, Loader, X } from "@/core/ui/web/icons.web.tsx";

const GROUP_HEADINGS: Record<UsageGroupBy, string> = {
  project: "Project",
  user: "User",
  provider: "Provider",
  model: "Model",
  day: "Day",
  chat: "Chat",
};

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
        <div className="px-1 py-6 text-center text-[13px] text-ink-400">
          Nothing to show yet.
        </div>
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
      <UsageScroller>
        <table className="w-full text-[13px] border-collapse min-w-[480px]">
          <thead>
            <tr className="text-left text-[11.5px] uppercase tracking-wide text-ink-400">
              <th className="font-medium px-2 py-2">
                {GROUP_HEADINGS[groupBy]}
              </th>
              <th className="font-medium px-2 py-2 text-right">Runs</th>
              <th className="font-medium px-2 py-2 text-right">Tokens</th>
              {drillable && <th className="w-8" />}
            </tr>
          </thead>
          <tbody>
            {groups.map((group) => (
              <tr
                key={group.key || group.label}
                className={`border-t border-line ${
                  drillable ? "cursor-pointer hover:bg-tint" : ""
                }`}
                onClick={drillable ? () => onDrillDown(group) : undefined}
              >
                <td className="px-2 py-2 text-ink-100 truncate max-w-[220px]">
                  {group.label}
                </td>
                <td className="px-2 py-2 text-right text-ink-200 font-mono">
                  {group.runs}
                </td>
                <td className="px-2 py-2 text-right text-ink-50 font-mono">
                  {usageFormatService.tokens(group.totalTokens)}
                </td>
                {drillable && (
                  <td className="px-1 py-2 text-ink-400">
                    <ChevronRight className="w-4 h-4" />
                  </td>
                )}
              </tr>
            ))}
          </tbody>
        </table>
      </UsageScroller>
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

  return (
    <UsagePanel
      title={`Runs in ${label}`}
      description={
        error
          ? `Could not load runs: ${error}`
          : `${records.length} ${plural(records.length, "run")}${hasMore ? " (more available)" : ""}`
      }
      action={
        <button
          type="button"
          onClick={onClose}
          className="h-8 w-8 rounded-md text-ink-300 hover:text-ink-50 hover:bg-tint-strong grid place-items-center"
          aria-label="Close run list"
        >
          <X className="w-4 h-4" />
        </button>
      }
    >
      {loading && records.length === 0 ? (
        <div className="px-1 py-6 flex items-center justify-center gap-2 text-[13px] text-ink-300">
          <Loader className="w-4 h-4 animate-spin" /> Loading runs…
        </div>
      ) : records.length === 0 ? (
        <div className="px-1 py-6 text-center text-[13px] text-ink-400">
          No runs in this range.
        </div>
      ) : (
        <>
          <UsageScroller>
            <table className="w-full text-[12.5px] border-collapse min-w-[640px]">
              <thead>
                <tr className="text-left text-[11.5px] uppercase tracking-wide text-ink-400">
                  <th className="font-medium px-2 py-2">When (UTC)</th>
                  <th className="font-medium px-2 py-2">Chat</th>
                  <th className="font-medium px-2 py-2">User</th>
                  <th className="font-medium px-2 py-2">Model</th>
                  <th className="font-medium px-2 py-2 text-right">In</th>
                  <th className="font-medium px-2 py-2 text-right">Out</th>
                  <th className="font-medium px-2 py-2 text-right">Cache</th>
                </tr>
              </thead>
              <tbody>
                {records.map((record) => (
                  <tr
                    key={`${record.chatId}-${record.at}`}
                    className="border-t border-line align-top"
                  >
                    <td className="px-2 py-2 text-ink-300 font-mono whitespace-nowrap">
                      {formatUtcDateTime(record.at)}
                    </td>
                    <td className="px-2 py-2 text-ink-200 font-mono">
                      {record.chatId}
                      {record.applicationId ? (
                        <span className="ml-1.5 text-[10.5px] text-accent-green">
                          app: {record.applicationId}
                        </span>
                      ) : (
                        record.scheduled && (
                          <span className="ml-1.5 text-[10.5px] text-accent-green">
                            scheduled
                          </span>
                        )
                      )}
                    </td>
                    <td className="px-2 py-2 text-ink-200 truncate max-w-[180px]">
                      {record.userEmail || "—"}
                    </td>
                    <td className="px-2 py-2 text-ink-200 truncate max-w-[180px]">
                      {record.model || record.provider || "—"}
                    </td>
                    <td className="px-2 py-2 text-right text-ink-200 font-mono">
                      {usageFormatService.tokens(record.inputTokens)}
                    </td>
                    <td className="px-2 py-2 text-right text-ink-200 font-mono">
                      {usageFormatService.tokens(record.outputTokens)}
                    </td>
                    <td className="px-2 py-2 text-right text-ink-300 font-mono">
                      {usageFormatService.tokens(
                        record.cacheReadTokens + record.cacheWriteTokens,
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </UsageScroller>
          {hasMore && (
            <button
              type="button"
              onClick={onLoadMore}
              disabled={loading}
              className="mt-2 h-9 px-3 rounded-md bg-tint-strong hover:bg-tint-active text-[13px]
                     text-ink-100 disabled:opacity-60"
            >
              {loading ? "Loading…" : "Load more runs"}
            </button>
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
    <section className="min-w-0 border-t border-line">
      <header className="px-5 pt-4 flex items-start gap-3">
        <div className="flex-1 min-w-0">
          <h3 className="text-[15px] font-semibold text-ink-50">{title}</h3>
          <p className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            {description}
          </p>
        </div>
        {action}
      </header>
      <div className="px-5 py-4">{children}</div>
    </section>
  );
}

function UsageScroller({ children }: { children: ReactNode }) {
  return <div className="overflow-x-auto touch-scroll">{children}</div>;
}
