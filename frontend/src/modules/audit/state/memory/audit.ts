import { auditApi } from "@/modules/audit/transport/http/auditApi.ts";
import { AuditLogService } from "@/modules/audit/state/memory/auditLogService.ts";
import { createAuditLogStore } from "@/modules/audit/state/memory/auditLogStore.ts";

/** Audit filters, results and in-flight request sequencing share one mount. */
export function createAuditLog() {
  const store = createAuditLogStore();
  return {
    store,
    commands: new AuditLogService(auditApi, store),
    exportUrl: auditApi.exportUrl,
  };
}
