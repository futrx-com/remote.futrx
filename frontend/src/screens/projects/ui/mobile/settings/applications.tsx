import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useProjectApplications } from "@/modules/applications/hooks/useApplications.ts";
import { ApplicationsSection } from "@/modules/applications/ui/mobile/ApplicationsSection.tsx";
import { Server } from "@/core/ui/mobile/icons.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/useProjectSettings.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/mobile/ProjectSettingsPanels.tsx";

/** The project Applications page. The extension re-sync comes from the workspace, which native has no context for. */
export function ProjectApplicationsPage({
  onApplicationsSettled,
}: {
  onApplicationsSettled: () => void;
}) {
  const { auth } = useAuthContext();
  const { project } = useProjectSettings();
  const applications = useProjectApplications({
    project,
    enabled: true,
    managesPackages: auth.isAdmin,
    onApplicationsSettled,
  });

  return (
    <ProjectSettingsPanel
      title="Applications"
      description="Install and manage databases and services in this project's container."
      Icon={Server}
    >
      <ApplicationsSection controller={applications} />
    </ProjectSettingsPanel>
  );
}
