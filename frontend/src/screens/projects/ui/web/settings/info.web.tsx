import { useProjectUsage } from "@/modules/usage/hooks/web/useProjectUsage.web.ts";
import { ProjectInfoSection } from "@/modules/projects/ui/web/project-containers/ProjectInfoSection.web.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/web/useProjectSettings.web.ts";
import { ProjectHeader } from "@/modules/projects/ui/web/ProjectSettingsPanels.web.tsx";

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
