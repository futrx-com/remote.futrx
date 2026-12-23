import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { useServerInfo } from "@/modules/server/hooks/useServerInfo.ts";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot.tsx";
import { Edit, Settings } from "@/core/ui/mobile/icons.tsx";
import { Div } from "@/core/ui/mobile/Dom";
import { ProjectActions } from "@/modules/projects/ui/mobile/project-containers/ProjectActions.tsx";
import { ProjectNameSettings } from "@/modules/projects/ui/mobile/project-containers/ProjectNameSettings.tsx";
import { ProjectResourceLimits } from "@/modules/projects/ui/mobile/project-containers/ProjectResourceLimits.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/useProjectSettings.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/mobile/ProjectSettingsPanels.tsx";

/** The project Settings page — name, resource limits and lifecycle. */
export function ProjectGeneralPage() {
  const { auth } = useAuthContext();
  const { project, controller, renameProject, deleteProject, openChat } =
    useProjectSettings();
  const permissions = useEffectivePermissions(project.id);
  const canControls = permissions["projects.controls.manage"] === true;
  const serverInfo = useServerInfo(true);
  const infoRecord = controller.info.record;

  return (
    <Div className="gap-4">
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
          onOpenChat={openChat}
        />
      </ProjectSettingsPanel>
    </Div>
  );
}
