import { auditApi } from "@/modules/audit/transport/http/web/auditApi.web.ts";
import { AuditLogService } from "@/modules/audit/state/memory/web/auditLogService.web.ts";
import { createAuditLogStore } from "@/modules/audit/state/memory/web/auditLogStore.web.ts";

/** Audit filters, results and in-flight request sequencing share one mount. */
export function createAuditLog() {
  const store = createAuditLogStore();
  return {
    store,
    commands: new AuditLogService(auditApi, store),
    exportUrl: auditApi.exportUrl,
  };
}
