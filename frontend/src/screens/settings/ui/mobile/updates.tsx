import { AppUpdates } from "@/modules/applications/ui/mobile/AppUpdates.tsx";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useSelfUpdate } from "@/modules/server/hooks/useSelfUpdate.ts";
import { useReleaseNotes } from "@/modules/server/hooks/useReleaseNotes.ts";
import { UpdatesSettings } from "@/modules/server/ui/mobile/UpdatesSettings.tsx";
import { SettingsNotice } from "@/core/ui/mobile/SettingsNotice.tsx";

/** The Updates settings page. */
export function UpdatesSettingsPage() {
  const { auth } = useAuthContext();
  const marketplace = useMarketplace();
  const selfUpdate = useSelfUpdate(auth.isAdmin);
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
      onCheck={async () => {
        await Promise.all([selfUpdate.check(), marketplace?.refresh()]);
      }}
      onApply={selfUpdate.apply}
    >
      <AppUpdates />
    </UpdatesSettings>
  );
}
