import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { EmptyState } from "@/core/ui/web/EmptyState.tsx";
import { Key } from "@/core/ui/web/icons.tsx";
import { ProjectSecretsSection } from "@/modules/projects/ui/web/project-containers/ProjectSecretsSection.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/useProjectSettings.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/web/ProjectSettingsPanels.tsx";

/** `/projects/:projectId/settings/secrets` */
export function ProjectSecretsPage() {
  const { secretsDescription } = useProjectSettingsPresentation();
  const { project, controller, secretDraft, setSecretDraft } =
    useProjectSettings();
  const permissions = useEffectivePermissions(project.id);

  if (permissions["projects.secrets.manage"] !== true) {
    return (
      <EmptyState text="You do not have permission to manage project secrets." />
    );
  }
  return (
    <ProjectSettingsPanel
      title="Project secrets"
      description={secretsDescription(controller.secrets.record)}
      Icon={Key}
    >
      <ProjectSecretsSection
        record={controller.secrets.record}
        draft={secretDraft}
        onDraftChange={setSecretDraft}
        onSave={controller.secrets.save}
        onDelete={controller.secrets.remove}
      />
    </ProjectSettingsPanel>
  );
}
