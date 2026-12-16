import { FRONTEND_BUILD } from "@/core/constants/web/build.web.ts";
import { claimChunkReload } from "@/modules/chat/state/persistent/web/mermaidChunkReloadStorage.web.ts";

// A diagram chunk that fails to load usually means this page predates a deploy
// that replaced its assets, or the fetch was cut off mid-flight. Reload once
// per build so the page picks up assets the server actually serves; if the
// same build fails again, keep the page and let the fallback explain.
function reloadForChunkLoadError(): boolean {
  const running =
    document.querySelector<HTMLMetaElement>(
      `meta[name="${FRONTEND_BUILD.metaName}"]`,
    )?.content || "dev";
  if (!claimChunkReload(running)) return false;
  window.location.reload();
  return true;
}

/** The guard a diagram calls when its chunk fails to load; see above. */
export function useChunkReloadGuard(): () => boolean {
  return reloadForChunkLoadError;
}
