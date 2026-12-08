import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { ProjectSettingsTab, SettingsTab } from "@/core/models/routes.ts";
import { Server } from "@/core/ui/icons.tsx";

const ApplicationsSettingsPage = lazy(() =>
  import("@/modules/applications/ui/pages/ApplicationsSettingsPage.tsx").then(
    (m) => m.ApplicationsSettingsPage,
  ),
);
const ProjectApplicationsPage = lazy(() =>
  import("@/modules/applications/ui/pages/ProjectApplicationsPage.tsx").then(
    (m) => m.ProjectApplicationsPage,
  ),
);

/** What the applications module mounts in the app; combined in app/router.tsx. */
export const applicationsRouter: ModuleRouter<SettingsTab, ProjectSettingsTab> =
  {
    settings: [
      {
        id: "applications",
        label: "Applications",
        description:
          "Install databases and services that run globally on this server.",
        Icon: Server,
        order: 90,
        page: ApplicationsSettingsPage,
      },
    ],
    projectSettings: [
      {
        id: "applications",
        label: "Applications",
        description:
          "Install databases and other services into this project's container.",
        Icon: Server,
        order: 40,
        page: ProjectApplicationsPage,
      },
    ],
  };
