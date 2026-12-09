import { projectPreviewUrlService } from "@/core/services/projectPreviewUrlService.ts";

const projectPreviewUrl = { projectPreviewUrlService };

export function useProjectPreviewUrl() {
  return projectPreviewUrl;
}
