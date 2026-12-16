import { usageChartService } from "@/modules/usage/services/usageChartService.web.ts";

const usageChart = { usageChartService };

export function useUsageChart() {
  return usageChart;
}
