import { useProjectUsage } from "@/modules/usage/hooks/useProjectUsage.ts";
import { Div } from "@/core/ui/mobile/Dom";
import { ProjectInfoSection } from "@/modules/projects/ui/mobile/project-containers/ProjectInfoSection.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/useProjectSettings.ts";
import { ProjectHeader } from "@/modules/projects/ui/mobile/ProjectSettingsPanels.tsx";

/** The project Info page. */
export function ProjectInfoPage() {
  const { project, controller } = useProjectSettings();
  const usage = useProjectUsage(project.id);
  const infoRecord = controller.info.record;
  return (
    <Div className="gap-3">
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
    </Div>
  );
}
