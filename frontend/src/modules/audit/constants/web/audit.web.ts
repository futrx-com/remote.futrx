import type { AuditFilters } from "@/modules/audit/models/web/audit.web.ts";

export const EMPTY_AUDIT_FILTERS: AuditFilters = {
  actor: "",
  action: "",
  from: "",
  to: "",
};
