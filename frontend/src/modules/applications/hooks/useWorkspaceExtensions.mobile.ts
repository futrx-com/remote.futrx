import { applicationsService } from "@/modules/applications/services/applicationsService.ts";

export function useWorkspaceExtensions() {
  return applicationsService.uiExtensions;
}
