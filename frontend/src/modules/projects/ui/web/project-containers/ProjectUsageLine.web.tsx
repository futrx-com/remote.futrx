import { useUsageFormat } from "@/core/hooks/useUsageFormat.ts";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import type { UsageSummary } from "@/modules/usage/models/usage.ts";

import { Activity } from "@/core/ui/web/icons.web.tsx";

/**
 * Month-to-date token usage for one project, shown under the project header.
 * It is deliberately one line: the full breakdown lives on Settings → Usage.
 */
export function ProjectUsageLine({
  summary,
  loading,
  error,
}: {
  summary: UsageSummary | null;
  loading: boolean;
  error: string | null;
}) {
  const { usageFormatService } = useUsageFormat();
  const { plural } = useTextFormat();

  if (error) return null;

  const totals = summary?.totals;
  const detail =
    loading && !summary
      ? "Loading…"
      : !totals || totals.runs === 0
        ? "No agent runs yet this month"
        : `${usageFormatService.tokens(totals.totalTokens)} tokens · ${
            totals.runs
          } ${plural(totals.runs, "run")}`;

  return (
    <div className="mt-2 inline-flex items-center gap-2 text-[12px] text-ink-300">
      <Activity className="w-3.5 h-3.5 text-accent-green flex-none" />
      <span className="text-ink-400">This month:</span>
      <span className="text-ink-200">{detail}</span>
    </div>
  );
}
