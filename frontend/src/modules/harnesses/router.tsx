import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Bot } from "@/core/ui/icons.tsx";

const HarnessesSettingsPage = lazy(() => import("@/modules/harnesses/ui/pages/HarnessesSettingsPage.tsx").then((m) => m.HarnessesSettingsPage));

/** What the harnesses module mounts in the app; combined in app/router.tsx. */
export const harnessesRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "harnesses",
      label: "Harnesses",
      description: "Configure harness access and authentication.",
      Icon: Bot,
      order: 30,
      page: HarnessesSettingsPage,
    },
  ],
};
