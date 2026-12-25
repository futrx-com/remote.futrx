import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { Key, Lock } from "@/core/ui/mobile/icons.tsx";
import { Div } from "@/core/ui/mobile/Dom";
import { ProjectSecretsSection } from "@/modules/projects/ui/mobile/project-containers/ProjectSecretsSection.tsx";
import { ProtectedSecretsSection } from "@/modules/projects/ui/mobile/project-containers/ProtectedSecretsSection.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/useProjectSettings.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/mobile/ProjectSettingsPanels.tsx";

/** The project Secrets page. */
export function ProjectSecretsPage() {
  const { secretsDescription, protectedSecretsDescription } =
    useProjectSettingsPresentation();
  const { project, controller, secretDraft, setSecretDraft } =
    useProjectSettings();
  const permissions = useEffectivePermissions(project.id);

  if (permissions["projects.secrets.manage"] !== true) {
    return (
      <EmptyState text="You do not have permission to manage project secrets." />
    );
  }
  const { secrets, protectedSecrets } = controller;
  return (
    <Div className="gap-4">
      <ProjectSettingsPanel
        title="Secrets agents can read"
        description={secretsDescription(secrets.record)}
        Icon={Key}
      >
        <ProjectSecretsSection
          record={secrets.record}
          draft={secretDraft}
          onDraftChange={setSecretDraft}
          onSave={secrets.save}
          onDelete={secrets.remove}
        />
      </ProjectSettingsPanel>
      <ProjectSettingsPanel
        title="Protected secrets"
        description={protectedSecretsDescription(protectedSecrets.record)}
        Icon={Lock}
      >
        {/* Keyed so that an open form never moves to another project. */}
        <ProtectedSecretsSection
          key={project.id}
          record={protectedSecrets.record}
          onSave={protectedSecrets.save}
          onDelete={protectedSecrets.remove}
        />
      </ProjectSettingsPanel>
    </Div>
  );
}
