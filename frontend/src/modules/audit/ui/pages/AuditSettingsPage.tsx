import { useState } from "preact/hooks";
import { createAuditLog } from "@/modules/audit/services/audit.ts";
import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { useAuditLog } from "@/modules/audit/hooks/useAuditLog.ts";
import { AuditLogSettings } from "@/modules/audit/ui/AuditLogSettings.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/** `/settings/audit` */
export function AuditSettingsPage() {
  const { auth } = useAuthContext();
  const [dependencies] = useState(createAuditLog);
  const auditLog = useAuditLog(auth.isAdmin, dependencies);

  if (!auth.isAdmin) {
    return <SettingsNotice>The audit log is visible to server administrators only.</SettingsNotice>;
  }
  return (
    <AuditLogSettings
      entries={auditLog.entries}
      filters={auditLog.filters}
      loading={auditLog.loading}
      loadingMore={auditLog.loadingMore}
      hasMore={auditLog.hasMore}
      error={auditLog.error}
      exportUrl={auditLog.exportUrl}
      onFiltersChange={auditLog.setFilters}
      onRefresh={auditLog.refresh}
      onLoadMore={auditLog.loadMore}
    />
  );
}
