import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/core/models/routes.ts";
import { Download, Info } from "@/core/ui/icons.tsx";

const UpdatesSettingsPage = lazy(() =>
  import("@/modules/server/ui/pages/UpdatesSettingsPage.tsx").then(
    (m) => m.UpdatesSettingsPage,
  ),
);
const InfoSettingsPage = lazy(() =>
  import("@/modules/server/ui/pages/InfoSettingsPage.tsx").then(
    (m) => m.InfoSettingsPage,
  ),
);

/** What the server module mounts in the app; combined in app/router.tsx. */
export const serverRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "updates",
      label: "Updates",
      description: "Check for new releases and install them.",
      Icon: Download,
      order: 100,
      page: UpdatesSettingsPage,
    },
    {
      id: "info",
      label: "Info",
      description: "View details about the main parent server.",
      Icon: Info,
      order: 110,
      page: InfoSettingsPage,
    },
  ],
};
