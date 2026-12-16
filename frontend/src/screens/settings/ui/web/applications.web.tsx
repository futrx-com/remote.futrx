import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { useSyncExtensions } from "@/modules/applications/hooks/web/useExtensions.web.ts";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useGlobalApplications } from "@/modules/applications/hooks/web/useApplications.web.ts";
import { ApplicationsSection } from "@/modules/applications/ui/web/ApplicationsSection.web.tsx";
import { SettingsNotice } from "@/core/ui/web/SettingsNotice.web.tsx";

/** `/settings/applications` */
export function ApplicationsSettingsPage() {
  const { auth } = useAuthContext();
  const { projects } = useWorkspaceContext();
  const syncExtensions = useSyncExtensions();
  const applications = useGlobalApplications({
    enabled: auth.isAdmin,
    managesPackages: auth.isAdmin,
    onApplicationsSettled: syncExtensions,
  });

  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        Global applications are managed by server administrators.
      </SettingsNotice>
    );
  }
  return (
    <ApplicationsSection
      controller={applications}
      projectNames={new Map(projects.map((p) => [p.id, p.name || p.slug]))}
    />
  );
}
