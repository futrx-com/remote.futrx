import { EXTENSION_SLOTS } from "@/modules/applications/constants/web/extensions.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/web/useEffectivePermissions.web.ts";
import { useServerInfo } from "@/modules/server/hooks/web/useServerInfo.web.ts";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.web.tsx";
import { Edit, Settings } from "@/core/ui/web/icons.web.tsx";
import { ProjectActions } from "@/modules/projects/ui/web/project-containers/ProjectActions.web.tsx";
import { ProjectNameSettings } from "@/modules/projects/ui/web/project-containers/ProjectNameSettings.web.tsx";
import { ProjectResourceLimits } from "@/modules/projects/ui/web/project-containers/ProjectResourceLimits.web.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/web/useProjectSettings.web.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/web/ProjectSettingsPanels.web.tsx";

/** `/projects/:projectId/settings/general` — name, resource limits and lifecycle. */
export function ProjectGeneralPage() {
  const { auth } = useAuthContext();
  const { project, controller, renameProject, deleteProject } =
    useProjectSettings();
  const permissions = useEffectivePermissions(project.id);
  const canControls = permissions["projects.controls.manage"] === true;
  const serverInfo = useServerInfo(true);
  const infoRecord = controller.info.record;

  return (
    <div class="space-y-4">
      <ExtensionSlot
        name={EXTENSION_SLOTS.projectSettingsPanel}
        scope="project"
        projectId={project.id}
      />
      <ProjectSettingsPanel
        title="Project name"
        description="The name shown in the sidebar and project lists."
        Icon={Edit}
      >
        <ProjectNameSettings
          project={project}
          canRename={canControls}
          onRename={renameProject}
        />
      </ProjectSettingsPanel>
      <ProjectResourceLimits
        effective={infoRecord.data?.limits}
        overrides={
          infoRecord.data
            ? infoRecord.data.limitOverrides
            : project.resourceLimits
        }
        loading={infoRecord.loading}
        isAdmin={auth.isAdmin && canControls}
        serverMemoryTotalBytes={serverInfo.info?.memory.totalBytes}
        serverMemoryLoading={serverInfo.loading}
        onSave={controller.info.setLimits}
      />
      <ProjectSettingsPanel
        title="Project lifecycle"
        description={`Current status: ${project.status || "unknown"}`}
        Icon={Settings}
      >
        <ProjectActions
          project={project}
          onStart={controller.info.start}
          onStop={controller.info.stop}
          onRestart={controller.info.restart}
          onDelete={deleteProject}
        />
      </ProjectSettingsPanel>
    </div>
  );
}
