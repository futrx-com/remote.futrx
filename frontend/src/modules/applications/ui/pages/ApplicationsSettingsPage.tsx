import { extensionHost } from "@/modules/extensions/services/extensionHost.ts";
import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { useGlobalApplications } from "@/modules/applications/hooks/useApplications.ts";
import { ApplicationsSection } from "@/modules/applications/ui/ApplicationsSection.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/** `/settings/applications` */
export function ApplicationsSettingsPage() {
  const { auth } = useAuthContext();
  const applications = useGlobalApplications({
    enabled: auth.isAdmin,
    managesPackages: auth.isAdmin,
    onApplicationsSettled: extensionHost.sync,
  });

  if (!auth.isAdmin) {
    return <SettingsNotice>Global applications are managed by server administrators.</SettingsNotice>;
  }
  return <ApplicationsSection controller={applications} />;
}
