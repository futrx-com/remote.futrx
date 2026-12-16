import { usageApi } from "@/modules/usage/transport/http/web/usageApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const usageService = {
  projectSummary: usageApi.projectSummary.bind(usageApi),
  rebuild: usageApi.rebuild.bind(usageApi),
  records: usageApi.records.bind(usageApi),
  summary: usageApi.summary.bind(usageApi),
};
