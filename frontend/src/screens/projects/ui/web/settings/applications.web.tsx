import { useSyncExtensions } from "@/modules/applications/hooks/web/useExtensions.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useProjectApplications } from "@/modules/applications/hooks/web/useApplications.web.ts";
import { ApplicationsSection } from "@/modules/applications/ui/web/ApplicationsSection.web.tsx";
import { Server } from "@/core/ui/web/icons.web.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/web/useProjectSettings.web.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/web/ProjectSettingsPanels.web.tsx";

/** `/projects/:projectId/settings/applications` */
export function ProjectApplicationsPage() {
  const { auth } = useAuthContext();
  const syncExtensions = useSyncExtensions();
  const { project } = useProjectSettings();
  const applications = useProjectApplications({
    project,
    enabled: true,
    managesPackages: auth.isAdmin,
    onApplicationsSettled: syncExtensions,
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
