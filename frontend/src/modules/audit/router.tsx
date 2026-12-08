import { lazy } from "preact-iso";
import type { ModuleRouter } from "@/core/models/routes.ts";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Activity } from "@/core/ui/icons.tsx";

const AuditSettingsPage = lazy(() => import("@/modules/audit/ui/pages/AuditSettingsPage.tsx").then((m) => m.AuditSettingsPage));

/** What the audit module mounts in the app; combined in app/router.tsx. */
export const auditRouter: ModuleRouter<SettingsTab> = {
  settings: [
    {
      id: "audit",
      label: "Audit log",
      description: "Review who did what on this server.",
      Icon: Activity,
      order: 70,
      page: AuditSettingsPage,
    },
  ],
};
