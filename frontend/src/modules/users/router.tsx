import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Users } from "@/core/ui/icons.tsx";

const UsersSettingsPage = lazy(() => import("@/modules/users/ui/pages/UsersSettingsPage.tsx").then((m) => m.UsersSettingsPage));

/** What the users module mounts in the app; combined in app/router.tsx. */
export const usersRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "users",
      label: "Users",
      description: "Control who can access this server.",
      Icon: Users,
      order: 50,
      page: UsersSettingsPage,
    },
  ],
};
