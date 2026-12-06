import { useEffectivePermissions } from "@/modules/rbac/hooks/useEffectivePermissions.ts";
import { EmptyState } from "@/ui/EmptyState.tsx";
import { Key } from "@/ui/icons.tsx";
import { ProjectSecretsSection } from "@/modules/projects/components/project-containers/ProjectSecretsSection.tsx";
import { useProjectSettings } from "@/modules/projects/state/ProjectSettingsContext.ts";
import { ProjectSettingsPanel, secretsDescription } from "@/modules/projects/components/ProjectSettingsPanels.tsx";

/** `/projects/:projectId/settings/secrets` */
export function ProjectSecretsPage() {
  const { project, controller, secretDraft, setSecretDraft } = useProjectSettings();
  const permissions = useEffectivePermissions(project.id);

  if (permissions["projects.secrets.manage"] !== true) {
    return <EmptyState text="You do not have permission to manage project secrets." />;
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
