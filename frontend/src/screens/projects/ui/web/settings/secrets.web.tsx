import { useProjectSettingsPresentation } from "@/modules/projects/hooks/web/useProjectSettingsPresentation.web.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/web/useEffectivePermissions.web.ts";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";
import { Key } from "@/core/ui/web/icons.web.tsx";
import { ProjectSecretsSection } from "@/modules/projects/ui/web/project-containers/ProjectSecretsSection.web.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/web/useProjectSettings.web.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/web/ProjectSettingsPanels.web.tsx";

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
