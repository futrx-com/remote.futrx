import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useGlobalApplications } from "@/modules/applications/hooks/useApplications.ts";
import { ApplicationsSection } from "@/modules/applications/ui/mobile/ApplicationsSection.tsx";
import { SettingsNotice } from "@/core/ui/mobile/SettingsNotice.tsx";

/** The Applications settings page. Projects and the extension re-sync come from the workspace, which native has no context for. */
export function ApplicationsSettingsPage({
  projectNames,
  onApplicationsSettled,
}: {
  projectNames: ReadonlyMap<string, string>;
  onApplicationsSettled: () => void;
}) {
  const { auth } = useAuthContext();
  const applications = useGlobalApplications({
    enabled: auth.isAdmin,
    managesPackages: auth.isAdmin,
    onApplicationsSettled,
  });

  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        Global applications are managed by server administrators.
      </SettingsNotice>
    );
  }
  return (
    <ApplicationsSection
      controller={applications}
      projectNames={projectNames}
    />
  );
}
