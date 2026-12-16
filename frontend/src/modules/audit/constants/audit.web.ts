import type { AuditFilters } from "@/modules/audit/models/audit.web.ts";

export const EMPTY_AUDIT_FILTERS: AuditFilters = {
  actor: "",
  action: "",
  from: "",
  to: "",
};
