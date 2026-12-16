import { useProjectSettingsPresentation } from "@/modules/projects/hooks/web/useProjectSettingsPresentation.web.ts";
import { useSharesDescription } from "@/modules/projects/hooks/web/useSharePresentation.web.ts";
import { useEffectivePermissions } from "@/modules/permissions/hooks/web/useEffectivePermissions.web.ts";
import { ExternalLink, Users } from "@/core/ui/web/icons.web.tsx";
import { ProjectPreviewSharesSection } from "@/modules/projects/ui/web/project-containers/ProjectPreviewSharesSection.web.tsx";
import { ProjectSharingSection } from "@/modules/projects/ui/web/project-containers/ProjectSharingSection.web.tsx";
import { useProjectSettings } from "@/modules/projects/hooks/web/useProjectSettings.web.ts";
import { ProjectSettingsPanel } from "@/modules/projects/ui/web/ProjectSettingsPanels.web.tsx";

/** `/projects/:projectId/settings/sharing` — members and public preview links. */
export function ProjectSharingPage() {
  const { accessDescription } = useProjectSettingsPresentation();
  const { project, controller } = useProjectSettings();
  const permissions = useEffectivePermissions(project.id);
  const { access, shares } = controller;

  const description = useSharesDescription(shares.record);

  return (
    <div class="space-y-4">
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
    </div>
  );
}
