import { useUsageFormat } from "@/core/hooks/useUsageFormat.ts";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import type { UsageSummary } from "@/modules/usage/models/usage.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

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
    <Div className="mt-2 inline-flex items-center gap-2 self-start">
      <Ico
        name="Activity"
        className="h-3.5 w-3.5 flex-none text-accent-green"
      />
      <Span className="text-[12px] text-ink-400">This month:</Span>
      <Span className="text-[12px] text-ink-200">{detail}</Span>
    </Div>
  );
}
