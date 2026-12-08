import type {
  ModuleRouter,
  SettingsTabRoute,
  WorkspaceRoute,
} from "@/core/models/routes.ts";
import type { ProjectSettingsTab, SettingsTab } from "@/core/models/routes.ts";
import { applicationsRouter } from "@/modules/applications/router.tsx";
import { auditRouter } from "@/modules/audit/router.tsx";
import { authRouter } from "@/modules/auth/router.tsx";
import { chatRouter } from "@/modules/chat/router.tsx";
import { emailRouter } from "@/modules/email/router.tsx";
import { extensionsRouter } from "@/modules/extensions/router.tsx";
import { harnessesRouter } from "@/modules/harnesses/router.tsx";
import { notificationsRouter } from "@/modules/notifications/router.tsx";
import { permissionsRouter } from "@/modules/permissions/router.tsx";
import { projectsRouter } from "@/modules/projects/router.tsx";
import { rbacRouter } from "@/modules/rbac/router.tsx";
import { serverRouter } from "@/modules/server/router.tsx";
import { settingsRouter } from "@/modules/settings/router.tsx";
import { usageRouter } from "@/modules/usage/router.tsx";
import { usersRouter } from "@/modules/users/router.tsx";
import { workspaceRouter } from "@/modules/workspace/router.tsx";

// Every module's router. Each module decides what it mounts; this file only
// collects them for app/router.tsx and the settings layouts.
const MODULE_ROUTERS: ModuleRouter<string, string>[] = [
  applicationsRouter,
  auditRouter,
  authRouter,
  chatRouter,
  emailRouter,
  extensionsRouter,
  harnessesRouter,
  notificationsRouter,
  permissionsRouter,
  projectsRouter,
  rbacRouter,
  serverRouter,
  settingsRouter,
  usageRouter,
  usersRouter,
  workspaceRouter,
];

const byOrder = (a: { order: number }, b: { order: number }) =>
  a.order - b.order;

export const WORKSPACE_ROUTES: WorkspaceRoute[] = MODULE_ROUTERS.flatMap(
  (router) => router.workspace ?? [],
);

/** Global settings tabs in tab-bar order. */
export const SETTINGS_TABS = MODULE_ROUTERS.flatMap(
  (router) => router.settings ?? [],
).sort(byOrder) as SettingsTabRoute<SettingsTab>[];

/** Project settings tabs in tab-bar order. */
export const PROJECT_SETTINGS_TABS = MODULE_ROUTERS.flatMap(
  (router) => router.projectSettings ?? [],
).sort(byOrder) as SettingsTabRoute<ProjectSettingsTab>[];
