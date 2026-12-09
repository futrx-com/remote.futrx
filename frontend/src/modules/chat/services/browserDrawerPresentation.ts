import { clamp } from "@/modules/chat/services/clamp.ts";

const defaultBrowserWidth = 720;
const minBrowserWidth = 360;
const maxBrowserWidth = 1100;

function buildInspectorUrl(url: string): string {
  if (!url || typeof window === "undefined") return "";
  const inspector = new URL("/__remote_inspector", url);
  inspector.searchParams.set("target", "/");
  inspector.searchParams.set("parent", window.location.origin);
  return inspector.toString();
}

function clampWidth(width: number, maxWidth = maxBrowserWidth): number {
  return clamp(width, minBrowserWidth, maxWidth);
}

function readBrowserWidth(readStored: () => string | null): number {
  if (typeof window === "undefined") return defaultBrowserWidth;
  const stored = Number(readStored());
  return Number.isFinite(stored) ? clampWidth(stored) : defaultBrowserWidth;
}

export const browserDrawerPresentation = {
  buildInspectorUrl,
  clampWidth,
  readBrowserWidth,
  minBrowserWidth,
  maxBrowserWidth,
};
