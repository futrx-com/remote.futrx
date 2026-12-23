import { projectApplicationsService } from "@/modules/applications/services/applicationsService.ts";

export function useProjectContainerApps() {
  return projectApplicationsService.listApps;
}
