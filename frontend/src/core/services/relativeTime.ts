import { plural } from "./plural.ts";

// "How long ago" labels.

/** Compact, from unix milliseconds: "12s ago", "3m ago", "30h ago". */
export function formatRelativeTime(timestamp: number): string {
  const seconds = Math.floor((Date.now() - timestamp) / 1000);
  if (seconds < 60) return `${seconds}s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  return `${Math.floor(seconds / 3600)}h ago`;
}

/** Spelled out, from unix seconds: "just now", "2 minutes ago". */
export function formatUpdateRelativeTime(
  unixSeconds: number,
  now = Date.now(),
): string {
  const elapsedSeconds = Math.max(0, Math.round(now / 1000 - unixSeconds));
  if (elapsedSeconds < 5) return "just now";
  if (elapsedSeconds < 60) return `${elapsedSeconds} seconds ago`;
  const elapsedMinutes = Math.floor(elapsedSeconds / 60);
  return `${elapsedMinutes} ${plural(elapsedMinutes, "minute")} ago`;
}
