import { View } from "react-native";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { useUsageChart } from "@/modules/usage/hooks/useUsageChart.ts";
import type { UsageDayPoint } from "@/modules/usage/models/usage.ts";

const CHART_HEIGHT = 160;
const MIN_VISIBLE_RATIO = 0.015;

/** Per-day token bars, drawn with plain views so the chart needs no library. */
export function UsageBarChart({ daily }: { daily: UsageDayPoint[] }) {
  const { usageChartService } = useUsageChart();
  const chart = usageChartService.build(daily);

  return (
    <Div className="overflow-hidden">
      <Div className="flex items-center gap-3 px-5 pt-4">
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[15px] font-semibold text-ink-50"
          >
            Daily usage
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            {chart.isEmpty
              ? "No runs recorded in this range."
              : `Peak day ${chart.peakLabel} tokens · UTC days`}
          </Span>
        </View>
      </Div>
      <Div className="px-5 py-4">
        <Div
          accessibilityLabel="Tokens per day"
          className="flex-row items-end gap-0.5 border-b border-line"
          style={{ height: CHART_HEIGHT }}
        >
          {chart.bars.map((bar) => (
            <Div
              key={bar.day}
              accessibilityLabel={bar.label}
              className={`min-w-0 flex-1 rounded-t-sm ${bar.value > 0 ? "bg-accent-blue" : ""}`}
              style={{
                height:
                  bar.value > 0
                    ? Math.max(bar.ratio, MIN_VISIBLE_RATIO) *
                      (CHART_HEIGHT - 6)
                    : 0,
              }}
            />
          ))}
        </Div>
        {chart.bars.length > 0 && (
          <Div className="mt-2 flex justify-between">
            <Span className="font-mono text-[11px] text-ink-400">
              {chart.bars[0].day}
            </Span>
            <Span className="font-mono text-[11px] text-ink-400">
              {chart.bars[chart.bars.length - 1].day}
            </Span>
          </Div>
        )}
      </Div>
    </Div>
  );
}
