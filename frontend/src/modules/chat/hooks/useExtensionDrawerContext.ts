import { browserDeviceId } from "@/core/state/persistent/browserDevice.ts";
import {
  PROJECT_PREVIEW_PORT_RANGE,
  PROJECT_PREVIEW_URL,
} from "@/core/constants/projectPreview.ts";
import { PUBLIC_HOSTNAME } from "@/core/constants/runtime.ts";

export function useExtensionDrawerContext(projectSlug?: string) {
  return {
    browserDeviceId,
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
