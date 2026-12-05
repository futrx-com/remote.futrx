import { extensionHost } from "@/modules/extensions/services/extensionHost.ts";
import { useAuthContext } from "@/modules/auth/context/AuthContext.tsx";
import { useProjectApplications } from "@/modules/applications/hooks/useApplications.ts";
import { ApplicationsSection } from "@/modules/applications/components/ApplicationsSection.tsx";
import { Server } from "@/ui/icons.tsx";
import { useProjectSettings } from "@/modules/projects/context/ProjectSettingsContext.ts";
import { ProjectSettingsPanel } from "@/modules/projects/components/ProjectSettingsPanels.tsx";

/** `/projects/:projectId/settings/applications` */
export function ProjectApplicationsPage() {
  const { auth } = useAuthContext();
  const { project } = useProjectSettings();
  const applications = useProjectApplications({
    project,
    enabled: true,
    managesPackages: auth.isAdmin,
    onApplicationsSettled: extensionHost.sync,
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
