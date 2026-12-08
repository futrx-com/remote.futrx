import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Monitor } from "@/core/ui/icons.tsx";

const AppearanceSettingsPage = lazy(() => import("@/modules/settings/ui/pages/AppearanceSettingsPage.tsx").then((m) => m.AppearanceSettingsPage));

/** What the settings module mounts in the app; combined in app/router.tsx. */
export const settingsRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "appearance",
      label: "Appearance",
      description: "Choose how Remote looks on this device.",
      Icon: Monitor,
      order: 10,
      page: AppearanceSettingsPage,
    },
  ],
};
