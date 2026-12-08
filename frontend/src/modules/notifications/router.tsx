import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Bell } from "@/core/ui/icons.tsx";

const NotificationsSettingsPage = lazy(() => import("@/modules/notifications/ui/pages/NotificationsSettingsPage.tsx").then((m) => m.NotificationsSettingsPage));

/** What the notifications module mounts in the app; combined in app/router.tsx. */
export const notificationsRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "notifications",
      label: "Notifications",
      description: "Get alerted when an agent needs you.",
      Icon: Bell,
      order: 20,
      page: NotificationsSettingsPage,
    },
  ],
};
