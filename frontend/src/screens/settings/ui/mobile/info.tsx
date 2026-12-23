import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useServerInfo } from "@/modules/server/hooks/useServerInfo.ts";
import { ServerInfoSettings } from "@/modules/server/ui/mobile/ServerInfoSettings.tsx";

/** The Server info settings page. */
export function InfoSettingsPage() {
  const { auth } = useAuthContext();
  const serverInfo = useServerInfo(true);
  return (
    <ServerInfoSettings
      currentEmail={auth.email}
      isAdmin={auth.isAdmin}
      info={serverInfo.info}
      loading={serverInfo.loading}
      refreshing={serverInfo.refreshing}
      error={serverInfo.error}
      onRefresh={serverInfo.refresh}
    />
  );
}
