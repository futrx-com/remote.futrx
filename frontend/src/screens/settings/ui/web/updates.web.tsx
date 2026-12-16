import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useSelfUpdateContext } from "@/modules/server/hooks/web/useSelfUpdateContext.web.ts";
import { useReleaseNotes } from "@/modules/server/hooks/web/useReleaseNotes.web.ts";
import { UpdatesSettings } from "@/modules/server/ui/web/UpdatesSettings.web.tsx";
import { SettingsNotice } from "@/core/ui/web/SettingsNotice.web.tsx";

/** `/settings/updates` */
export function UpdatesSettingsPage() {
  const { auth } = useAuthContext();
  const selfUpdate = useSelfUpdateContext();
  const releaseNotes = useReleaseNotes(
    auth.isAdmin && !selfUpdate.status?.lastCheck?.error,
    selfUpdate.status?.lastCheck?.latestTag,
  );

  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        Application updates are managed by server administrators.
      </SettingsNotice>
    );
  }
  return (
    <UpdatesSettings
      releaseNotes={releaseNotes}
      status={selfUpdate.status}
      updateTag={selfUpdate.updateTag}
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
