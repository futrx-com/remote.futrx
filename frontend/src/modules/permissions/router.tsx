import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { ShieldCheck } from "@/core/ui/icons.tsx";

const PermissionsSettingsPage = lazy(() => import("@/modules/permissions/ui/pages/PermissionsSettingsPage.tsx").then((m) => m.PermissionsSettingsPage));

/** What the permissions module mounts in the app; combined in app/router.tsx. */
export const permissionsRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "permissions",
      label: "Permissions",
      description: "Roles, assignments, and bindings.",
      Icon: ShieldCheck,
      order: 60,
      page: PermissionsSettingsPage,
    },
  ],
};
