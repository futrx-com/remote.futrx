import { requestJson } from "@/core/transport/http/apiRequest.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type { AuditFilters, AuditPage } from "@/modules/audit/models/audit.ts";
import { auditQuery } from "@/modules/audit/transport/http/auditQuery.ts";

export const auditApi = {
  list: (
    filters: AuditFilters,
    options: { limit?: number; cursor?: string } = {},
  ) =>
    requestJson<AuditPage>(
      "GET",
      API_ROUTES.audit.collection(
        auditQuery.searchParams(filters, options).toString(),
      ),
    ),
  // The export is a streamed download, so it is a URL for an anchor rather
  // than a fetch: only the time range narrows it, and it always returns the
  // audit entries as JSONL.
  exportUrl: (filters: AuditFilters) => {
    const params = auditQuery.exportParams(filters);
    return API_ROUTES.audit.export(params.toString());
  },
};
