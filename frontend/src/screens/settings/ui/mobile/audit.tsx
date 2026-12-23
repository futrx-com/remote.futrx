import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useAuditLog } from "@/modules/audit/hooks/useAuditLog.ts";
import { AuditLogSettings } from "@/modules/audit/ui/mobile/AuditLogSettings.tsx";
import { SettingsNotice } from "@/core/ui/mobile/SettingsNotice.tsx";

/** The Audit log settings page. */
export function AuditSettingsPage() {
  const { auth } = useAuthContext();
  const auditLog = useAuditLog(auth.isAdmin);

  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        The audit log is visible to server administrators only.
      </SettingsNotice>
    );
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
