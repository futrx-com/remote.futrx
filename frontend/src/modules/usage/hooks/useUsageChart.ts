import { usageChartService } from "@/modules/usage/services/usageChartService.ts";

const usageChart = { usageChartService };

export function useUsageChart() {
  return usageChart;
}
