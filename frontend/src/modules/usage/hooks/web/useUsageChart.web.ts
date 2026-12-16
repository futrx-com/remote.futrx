import { usageChartService } from "@/modules/usage/services/web/usageChartService.web.ts";

const usageChart = { usageChartService };

export function useUsageChart() {
  return usageChart;
}
