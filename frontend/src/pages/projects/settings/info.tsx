import { useProjectUsage } from "@/modules/usage/hooks/useProjectUsage.ts";
import { ProjectInfoSection } from "@/modules/projects/components/project-containers/ProjectInfoSection.tsx";
import { useProjectSettings } from "@/modules/projects/context/ProjectSettingsContext.ts";
import { ProjectHeader } from "@/modules/projects/components/ProjectSettingsPanels.tsx";

/** `/projects/:projectId/settings/info` */
export function ProjectInfoPage() {
  const { project, controller } = useProjectSettings();
  const usage = useProjectUsage(project.id);
  const infoRecord = controller.info.record;
  return (
    <div class="space-y-3">
      <ProjectHeader
        project={project}
        info={infoRecord.data}
        refreshedAt={infoRecord.refreshedAt}
        usageSummary={usage.summary}
        usageLoading={usage.loading}
        usageError={usage.error}
      />
      <ProjectInfoSection
        project={project}
        record={infoRecord}
        onRepairNetwork={controller.info.repairNetwork}
      />
    </div>
  );
}
