import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { useSelfUpdateContext } from "@/modules/server/state/memory/SelfUpdateContext.ts";
import { useReleaseNotes } from "@/modules/server/hooks/useReleaseNotes.ts";
import { UpdatesSettings } from "@/modules/server/ui/UpdatesSettings.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/** `/settings/updates` */
export function UpdatesSettingsPage() {
  const { auth } = useAuthContext();
  const selfUpdate = useSelfUpdateContext();
  const releaseNotes = useReleaseNotes(
    auth.isAdmin && !selfUpdate.status?.lastCheck?.error,
    selfUpdate.status?.lastCheck?.latestTag,
  );

  if (!auth.isAdmin) {
    return <SettingsNotice>Application updates are managed by server administrators.</SettingsNotice>;
  }
  return (
    <UpdatesSettings
      releaseNotes={releaseNotes}
      status={selfUpdate.status}
      loading={selfUpdate.loading}
      checking={selfUpdate.checking}
      applying={selfUpdate.applying}
      restarting={selfUpdate.restarting}
      error={selfUpdate.error}
      onCheck={selfUpdate.check}
      onApply={selfUpdate.apply}
    />
  );
}
