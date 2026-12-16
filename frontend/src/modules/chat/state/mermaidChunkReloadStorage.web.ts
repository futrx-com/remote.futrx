import { SESSION_STORAGE_KEYS } from "@/core/constants/web/storageKeys.web.ts";

/**
 * Records that this tab is reloading for `build` after a diagram chunk failed.
 * False when it already reloaded for that build, or when nothing could be
 * recorded: unrecorded, a persistent failure would reload forever.
 */
export function claimChunkReload(build: string): boolean {
  try {
    if (
      sessionStorage.getItem(SESSION_STORAGE_KEYS.mermaidChunkReload) === build
    )
      return false;
    sessionStorage.setItem(SESSION_STORAGE_KEYS.mermaidChunkReload, build);
  } catch {
    return false;
  }
  return true;
}
