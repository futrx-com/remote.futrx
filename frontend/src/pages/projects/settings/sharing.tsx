import { useEffectivePermissions } from "@/modules/rbac/hooks/useEffectivePermissions.ts";
import { ExternalLink, Users } from "@/ui/icons.tsx";
import { ProjectPreviewSharesSection } from "@/modules/projects/components/project-containers/ProjectPreviewSharesSection.tsx";
import { ProjectSharingSection } from "@/modules/projects/components/project-containers/ProjectSharingSection.tsx";
import { useProjectSettings } from "@/modules/projects/state/ProjectSettingsContext.ts";
import {
  ProjectSettingsPanel,
  accessDescription,
  sharesDescription,
} from "@/modules/projects/components/ProjectSettingsPanels.tsx";

/** `/projects/:projectId/settings/sharing` — members and public preview links. */
export function ProjectSharingPage() {
  const { project, controller } = useProjectSettings();
  const permissions = useEffectivePermissions(project.id);
  const { access, shares } = controller;

  return (
    <div class="space-y-4">
      {permissions["projects.access.manage"] === true && (
        <ProjectSettingsPanel
          title="Project access"
          description={accessDescription(access.record)}
          Icon={Users}
        >
          <ProjectSharingSection record={access.record} onAdd={access.add} onRemove={access.remove} />
        </ProjectSettingsPanel>
      )}
      <ProjectSettingsPanel
        title="Public preview links"
        description={sharesDescription(shares.record)}
        Icon={ExternalLink}
      >
        <ProjectPreviewSharesSection record={shares.record} onCreate={shares.create} onRevoke={shares.revoke} />
      </ProjectSettingsPanel>
    </div>
  );
}
