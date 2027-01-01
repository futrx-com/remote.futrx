import { requestJson } from "@/core/transport/http/apiRequest";
import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  AppCredentials,
  AppInstance,
  AppInstallRequest,
  AppInstallRun,
} from "@/modules/applications/models/application.ts";

// Project-scoped application management. Spread into projectApi.
export const projectApplicationsApi = {
  listApplications: (id: string) =>
    requestJson<AppInstance[]>("GET", API_ROUTES.projects.applications(id)),

  installApplication: (id: string, req: AppInstallRequest) =>
    requestJson<AppInstallRun>(
      "POST",
      API_ROUTES.projects.applicationInstallations(id),
      req,
    ),

  applicationInstallations: (id: string) =>
    requestJson<AppInstallRun[]>(
      "GET",
      API_ROUTES.projects.applicationInstallations(id),
    ),

  startApplication: (id: string, appId: string) =>
    requestJson<AppInstance>(
      "POST",
      API_ROUTES.projects.applicationAction(id, appId, "start"),
    ),

  stopApplication: (id: string, appId: string) =>
    requestJson<AppInstance>(
      "POST",
      API_ROUTES.projects.applicationAction(id, appId, "stop"),
    ),

  setApplicationPort: (id: string, appId: string, port: number) =>
    requestJson<AppInstance>(
      "PUT",
      API_ROUTES.projects.applicationAction(id, appId, "port"),
      { port },
    ),

  uninstallApplication: (id: string, appId: string) =>
    requestJson<{ ok: boolean }>(
      "DELETE",
      API_ROUTES.projects.application(id, appId),
    ),

  applicationCredentials: (id: string, appId: string) =>
    requestJson<AppCredentials>(
      "GET",
      API_ROUTES.projects.applicationAction(id, appId, "credentials"),
    ),

  applicationLogs: (id: string, appId: string) =>
    requestJson<{ logs: string }>(
      "GET",
      API_ROUTES.projects.applicationAction(id, appId, "logs"),
    ),
};
