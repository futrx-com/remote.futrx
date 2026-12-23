import { useProjectSettingsPresentation } from "@/modules/projects/hooks/useProjectSettingsPresentation.ts";
import { useSharesDescription } from "@/modules/projects/hooks/useSharePresentation.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { ExternalLink, Users } from "@/core/ui/mobile/icons.tsx";
import { Div } from "@/core/ui/mobile/Dom";
import { ProjectPreviewSharesSection } from "@/modules/projects/ui/mobile/project-containers/ProjectPreviewSharesSection.tsx";
import { ProjectSharingSection } from "@/modules/projects/ui/mobile/project-containers/ProjectSharingSection.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/useProjectSettings.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/mobile/ProjectSettingsPanels.tsx";

/** The project Sharing page — members and public preview links. */
export function ProjectSharingPage() {
  const { accessDescription } = useProjectSettingsPresentation();
  const { project, controller } = useProjectSettings();
  const permissions = useEffectivePermissions(project.id);
  const { access, shares } = controller;

  const description = useSharesDescription(shares.record);

  return (
    <Div className="gap-4">
      {permissions["projects.access.manage"] === true && (
        <ProjectSettingsPanel
          title="Project access"
          description={accessDescription(access.record)}
          Icon={Users}
        >
          <ProjectSharingSection
            record={access.record}
            onAdd={access.add}
            onRemove={access.remove}
          />
        </ProjectSettingsPanel>
      )}
      <ProjectSettingsPanel
        title="Public preview links"
        description={description}
        Icon={ExternalLink}
      >
        <ProjectPreviewSharesSection
          record={shares.record}
          onCreate={shares.create}
          onRevoke={shares.revoke}
        />
      </ProjectSettingsPanel>
    </Div>
  );
}
