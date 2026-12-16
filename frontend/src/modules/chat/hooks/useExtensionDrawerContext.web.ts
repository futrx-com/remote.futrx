import {
  PROJECT_PREVIEW_PORT_RANGE,
  PROJECT_PREVIEW_URL,
} from "@/core/constants/web/projectPreview.web.ts";
import { PUBLIC_HOSTNAME } from "@/core/constants/web/runtime.web.ts";

export function useExtensionDrawerContext(projectSlug?: string) {
  return {
    projectPreviewUrl(port: number) {
      const { min, max } = PROJECT_PREVIEW_PORT_RANGE;
      if (
        !projectSlug ||
        !PUBLIC_HOSTNAME ||
        !Number.isInteger(port) ||
        port < min ||
        port > max
      ) {
        return undefined;
      }
      const { scheme, portSeparator, subdomain } = PROJECT_PREVIEW_URL;
      return `${scheme}://${projectSlug}${portSeparator}${port}.${subdomain}.${PUBLIC_HOSTNAME}/`;
    },
  };
}
