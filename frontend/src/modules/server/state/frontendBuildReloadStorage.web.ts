import { SESSION_STORAGE_KEYS } from "@/core/constants/web/storageKeys.web.ts";

// Which build this tab last reloaded for, kept in sessionStorage so a reload
// loop stops after one attempt per build.

export function readReloadedFor(): string | null {
  try {
    return sessionStorage.getItem(SESSION_STORAGE_KEYS.frontendBuildReload);
  } catch {
    return null;
  }
}

export function writeReloadedFor(build: string): boolean {
  try {
    sessionStorage.setItem(SESSION_STORAGE_KEYS.frontendBuildReload, build);
    return true;
  } catch {
    return false;
  }
}
