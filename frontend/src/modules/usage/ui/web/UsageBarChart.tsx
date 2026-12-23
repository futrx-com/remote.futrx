import { useUsageChart } from "@/modules/usage/hooks/useUsageChart.ts";

import type { UsageDayPoint } from "@/modules/usage/models/usage.ts";

const VIEW_WIDTH = 720;
const VIEW_HEIGHT = 120;
const MIN_VISIBLE_RATIO = 0.015;

/**
 * Per-day token bar chart drawn as inline SVG — no chart library, no runtime
 * measurement. The viewBox scales the drawing to whatever width the card
 * gets, so the only responsive rule needed is `w-full`.
 */
export function UsageBarChart({ daily }: { daily: UsageDayPoint[] }) {
  const { usageChartService } = useUsageChart();

  const chart = usageChartService.build(daily);
  const slot =
    chart.bars.length > 0 ? VIEW_WIDTH / chart.bars.length : VIEW_WIDTH;
  const barWidth = Math.max(1, slot * 0.62);

  return (
    <section className="overflow-hidden">
      <header className="px-5 pt-4 flex items-center gap-3">
        <div className="flex-1 min-w-0">
          <h3 className="text-[15px] font-semibold text-ink-50">Daily usage</h3>
          <p className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            {chart.isEmpty
              ? "No runs recorded in this range."
              : `Peak day ${chart.peakLabel} tokens · UTC days`}
          </p>
        </div>
      </header>

      <div className="px-5 py-4">
        <svg
          viewBox={`0 0 ${VIEW_WIDTH} ${VIEW_HEIGHT}`}
          preserveAspectRatio="none"
          className="w-full h-[160px] text-ink-400"
          role="img"
          aria-label="Tokens per day"
        >
          {/* Baseline. currentColor comes from the themed text class on the
              svg, so the axis stays visible in both light and dark. */}
          <line
            x1="0"
            y1={VIEW_HEIGHT - 0.5}
            x2={VIEW_WIDTH}
            y2={VIEW_HEIGHT - 0.5}
            stroke="currentColor"
            strokeWidth="1"
            opacity="0.3"
          />
          {chart.bars.map((bar, index) => {
            // Days with no runs draw nothing at all; the baseline already
            // shows where they sit, and an empty rect would need its own
            // per-theme colour to stay visible.
            if (bar.value <= 0) return null;
            // A quiet day still keeps a sliver of height so it reads as
            // "some activity" rather than "none".
            const height =
              Math.max(bar.ratio, MIN_VISIBLE_RATIO) * (VIEW_HEIGHT - 6);
            return (
              <rect
                key={bar.day}
                x={index * slot + (slot - barWidth) / 2}
                y={VIEW_HEIGHT - height}
                width={barWidth}
                height={height}
                rx="1.5"
                className="fill-accent-blue"
              >
                <title>{bar.label}</title>
              </rect>
            );
          })}
        </svg>
        {chart.bars.length > 0 && (
          <div className="mt-2 flex justify-between text-[11px] text-ink-400 font-mono">
            <span>{chart.bars[0].day}</span>
            <span>{chart.bars[chart.bars.length - 1].day}</span>
          </div>
        )}
      </div>
    </section>
  );
}
