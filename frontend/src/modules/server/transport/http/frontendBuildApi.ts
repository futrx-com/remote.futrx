import { sendHttpRequest } from "@/core/transport/http/http.ts";
import { FRONTEND_BUILD } from "@/core/constants/build.ts";
import type { FrontendBuildManifest } from "@/modules/server/models/frontendBuild.ts";

export const frontendBuildApi = {
  /** The build the server serves now, or null when it cannot say. */
  served: async (): Promise<string | null> => {
    const response = await sendHttpRequest(
      "GET",
      FRONTEND_BUILD.manifestUrl,
      undefined,
      {
        cache: "no-store",
      },
    );
    if (!response.ok) return null;
    const manifest =
      (await response.json()) as Partial<FrontendBuildManifest> | null;
    return typeof manifest?.build === "string" && manifest.build
      ? manifest.build
      : null;
  },
};
