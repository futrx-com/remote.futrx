import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useServerInfo } from "@/modules/server/hooks/web/useServerInfo.web.ts";
import { ServerInfoSettings } from "@/modules/server/ui/web/ServerInfoSettings.web.tsx";

/** `/settings/info` */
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
