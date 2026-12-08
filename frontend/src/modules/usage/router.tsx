import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Activity } from "@/core/ui/icons.tsx";

const UsageSettingsPage = lazy(() => import("@/modules/usage/ui/pages/UsageSettingsPage.tsx").then((m) => m.UsageSettingsPage));

/** What the usage module mounts in the app; combined in app/router.tsx. */
export const usageRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "usage",
      label: "Usage",
      description: "Track token usage per project, user, provider, and model.",
      Icon: Activity,
      adminOnly: true,
      order: 40,
      page: UsageSettingsPage,
    },
  ],
};
