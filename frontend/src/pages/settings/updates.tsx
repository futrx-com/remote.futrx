import { AppUpdates } from "@/modules/applications/ui/MarketplaceApplications.tsx";
import { useMarketplace } from "@/modules/applications/hooks/useMarketplace.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useSelfUpdateContext } from "@/modules/server/hooks/useSelfUpdateContext.ts";
import { useReleaseNotes } from "@/modules/server/hooks/useReleaseNotes.ts";
import { UpdatesSettings } from "@/modules/server/ui/UpdatesSettings.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/** `/settings/updates` */
export function UpdatesSettingsPage() {
  const { auth } = useAuthContext();
  const marketplace = useMarketplace();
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
      onCheck={async () => {
        await Promise.all([selfUpdate.check(), marketplace?.refresh()]);
      }}
      onApply={selfUpdate.apply}
    >
      <AppUpdates />
    </UpdatesSettings>
  );
}
