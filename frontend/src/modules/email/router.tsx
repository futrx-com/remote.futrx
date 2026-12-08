import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Mail } from "@/core/ui/icons.tsx";

const EmailSettingsPage = lazy(() => import("@/modules/email/ui/pages/EmailSettingsPage.tsx").then((m) => m.EmailSettingsPage));

/** What the email module mounts in the app; combined in app/router.tsx. */
export const emailRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "email",
      label: "Email",
      description: "Send mail from this server through SMTP.",
      Icon: Mail,
      order: 120,
      page: EmailSettingsPage,
    },
  ],
};
