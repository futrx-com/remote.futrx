import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import { Info, Key, Settings, Users } from "@/core/ui/icons.tsx";

const ProjectInfoPage = lazy(() =>
  import("@/modules/projects/ui/pages/ProjectInfoPage.tsx").then(
    (m) => m.ProjectInfoPage,
  ),
);
const ProjectGeneralPage = lazy(() =>
  import("@/modules/projects/ui/pages/ProjectGeneralPage.tsx").then(
    (m) => m.ProjectGeneralPage,
  ),
);
const ProjectSecretsPage = lazy(() =>
  import("@/modules/projects/ui/pages/ProjectSecretsPage.tsx").then(
    (m) => m.ProjectSecretsPage,
  ),
);
const ProjectSharingPage = lazy(() =>
  import("@/modules/projects/ui/pages/ProjectSharingPage.tsx").then(
    (m) => m.ProjectSharingPage,
  ),
);

/** What the projects module mounts in the app; combined in app/router.tsx. */
export const projectsRouter: ModuleRouter<string, ProjectSettingsTab> = {
  projectSettings: [
    {
      id: "info",
      label: "Info",
      description:
        "Inspect the container, operating system, resources, network, and agent tooling.",
      Icon: Info,
      order: 10,
      page: ProjectInfoPage,
    },
    {
      id: "general",
      label: "Settings",
      description:
        "Manage this project's container lifecycle and destructive actions.",
      Icon: Settings,
      order: 20,
      page: ProjectGeneralPage,
    },
    {
      id: "secrets",
      label: "Secrets",
      description:
        "Configure environment secrets passed to agents in this project.",
      Icon: Key,
      order: 30,
      page: ProjectSecretsPage,
    },
    {
      id: "sharing",
      label: "Sharing",
      description:
        "Control which registered users can access this project, and hand out public preview links.",
      Icon: Users,
      order: 50,
      page: ProjectSharingPage,
    },
  ],
};
