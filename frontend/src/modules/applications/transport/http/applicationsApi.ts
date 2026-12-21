import { requestJson } from "@/core/transport/http/apiRequest.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  DeveloperStatus,
  MarketplaceListing,
  AppCredentials,
  AppApplication,
  AppInstance,
  AppInstallRequest,
  AppInstallRun,
  AppPackage,
  AppPackageInstall,
  AppUIExtension,
} from "@/modules/applications/models/application.ts";

// Global (server-wide) application management. Catalog is shared by the
// project-scoped UI too.
export const applicationsApi = {
  developerMode: (enabled?: boolean) =>
    enabled === undefined
      ? requestJson<DeveloperStatus>("GET", API_ROUTES.applications.developer)
      : requestJson<DeveloperStatus>("PUT", API_ROUTES.applications.developer, {
          enabled,
        }),
  uploadPrivate: (file: File) =>
    requestJson<AppPackage>(
      "POST",
      API_ROUTES.applications.privateUpload,
      file.slice(0, file.size, "application/zip"),
    ),
  marketplace: () =>
    requestJson<MarketplaceListing[]>(
      "GET",
      API_ROUTES.applications.marketplace,
    ),
  applyRelease: (id: string, version: string) =>
    requestJson<AppPackage>(
      "POST",
      API_ROUTES.applications.marketplace +
        "/" +
        encodeURIComponent(id) +
        "/" +
        encodeURIComponent(version),
    ),

  catalog: () =>
    requestJson<AppApplication[]>("GET", API_ROUTES.applications.catalog),

  /** Extensions this user should load — installed, running, with their scope. */
  uiExtensions: () =>
    requestJson<AppUIExtension[]>("GET", API_ROUTES.applications.ui),

  /**
   * Admin-only list of packages stored on this server, including entries that
   * failed catalog validation.
   */
  packages: () =>
    requestJson<AppPackage[]>("GET", API_ROUTES.applications.packages),

  /**
   * Delete a stored package. `uninstallInstalled` uninstalls every copy
   * first; without it a package that is still installed is refused, so a plain
   * delete can never destroy a database's container as a side effect.
   */
  removePackage: (packageId: string, uninstallInstalled: boolean) =>
    requestJson<{ ok: boolean; uninstalled: AppPackageInstall[] }>(
      "DELETE",
      API_ROUTES.applications.package(packageId, uninstallInstalled),
    ),

  listGlobal: () =>
    requestJson<AppInstance[]>("GET", API_ROUTES.applications.collection),

  install: (req: AppInstallRequest) =>
    requestJson<AppInstallRun>(
      "POST",
      API_ROUTES.applications.installations,
      req,
    ),

  installations: () =>
    requestJson<AppInstallRun[]>("GET", API_ROUTES.applications.installations),

  start: (appId: string) =>
    requestJson<AppInstance>(
      "POST",
      API_ROUTES.applications.action(appId, "start"),
    ),

  stop: (appId: string) =>
    requestJson<AppInstance>(
      "POST",
      API_ROUTES.applications.action(appId, "stop"),
    ),

  setPort: (appId: string, port: number) =>
    requestJson<AppInstance>(
      "PUT",
      API_ROUTES.applications.action(appId, "port"),
      {
        port,
      },
    ),

  uninstall: (appId: string) =>
    requestJson<{ ok: boolean }>("DELETE", API_ROUTES.applications.item(appId)),

  credentials: (appId: string) =>
    requestJson<AppCredentials>(
      "GET",
      API_ROUTES.applications.action(appId, "credentials"),
    ),
};
