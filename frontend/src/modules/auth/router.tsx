import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/core/models/routes.ts";
import { ShieldCheck } from "@/core/ui/icons.tsx";

const SecuritySettingsPage = lazy(() =>
  import("@/modules/auth/ui/pages/SecuritySettingsPage.tsx").then(
    (m) => m.SecuritySettingsPage,
  ),
);

/** What the auth module mounts in the app; combined in app/router.tsx. */
export const authRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "security",
      label: "Security",
      description:
        "Manage two-factor authentication, sessions, and sign-in history.",
      Icon: ShieldCheck,
      order: 80,
      page: SecuritySettingsPage,
    },
  ],
};
