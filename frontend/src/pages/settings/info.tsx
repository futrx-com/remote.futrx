import { useAuthContext } from "@/modules/auth/context/AuthContext.tsx";
import { useServerInfo } from "@/modules/server/hooks/useServerInfo.ts";
import { ServerInfoSettings } from "@/modules/server/components/ServerInfoSettings.tsx";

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
