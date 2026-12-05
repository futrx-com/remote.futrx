import { auditApi } from "@/modules/audit/api/auditApi.ts";
import { AuditLogService } from "@/modules/audit/services/auditLogService.ts";
import { createAuditLogStore } from "@/modules/audit/stores/auditLogStore.ts";

/** Audit filters, results and in-flight request sequencing share one mount. */
export function createAuditLog() {
  const store = createAuditLogStore();
  return {
    store,
    commands: new AuditLogService(auditApi, store),
    exportUrl: auditApi.exportUrl,
  };
}
