import { textFormatService } from "@/core/services/textFormatService.ts";

// Absolute dates and times, in the viewer's locale unless the name says UTC.

function formatIsoDateTime(iso?: string): string {
  if (!iso) return "—";
  return new Date(iso).toLocaleString();
}

/** Like formatIsoDateTime, but shows the raw value if it cannot be parsed. */
function formatTimestampString(value: string): string {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString();
}

function formatUnixDateTime(unixSeconds?: number, missing = "—"): string {
  if (!unixSeconds || unixSeconds < 0) return missing;
  return new Date(unixSeconds * 1000).toLocaleString();
}

/** Date only: "Jan 5, 2026". */
function formatUnixDate(unixSeconds: number): string {
  if (!unixSeconds) return "unknown";
  return new Date(unixSeconds * 1000).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

/** Month, day and time without the year, from unix milliseconds. */
function formatMonthDayTime(ms: number): string {
  if (!ms) return "";
  return new Date(ms).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

/** As formatMonthDayTime, from unix seconds and with a two-digit hour. */
function formatUpdateTime(unixSeconds: number): string {
  return new Date(unixSeconds * 1000).toLocaleString([], {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** "YYYY-MM-DD HH:mm" in UTC, from unix milliseconds. */
function formatUtcDateTime(ms: number): string {
  return new Date(ms).toISOString().replace("T", " ").slice(0, 16);
}

// Lengths of time.

/** Container uptime: drops minutes once there are days; "—" when unknown. */
function formatUptime(seconds: number): string {
  if (!seconds || seconds < 0) return "—";
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  const parts: string[] = [];
  if (days) parts.push(`${days}d`);
  if (hours) parts.push(`${hours}h`);
  if (minutes && !days) parts.push(`${minutes}m`);
  if (parts.length === 0) parts.push(`${Math.floor(seconds)}s`);
  return parts.join(" ");
}

/** Server uptime: always ends in minutes; "Unavailable" when unknown. */
function formatServerUptime(seconds?: number): string {
  if (seconds == null || seconds <= 0) return "Unavailable";
  if (seconds < 60) return `${Math.floor(seconds)}s`;
  const days = Math.floor(seconds / 86400);
  const hours = Math.floor((seconds % 86400) / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  return [days ? `${days}d` : "", hours ? `${hours}h` : "", `${minutes}m`]
    .filter(Boolean)
    .join(" ");
}

/** How long a tool call took, from milliseconds. */
function formatElapsed(durationMs: number): string {
  if (durationMs < 1_000) return `${durationMs}ms`;
  if (durationMs < 60_000)
    return `${(durationMs / 1_000).toFixed(durationMs < 10_000 ? 1 : 0)}s`;
  const minutes = Math.floor(durationMs / 60_000);
  const seconds = Math.round((durationMs % 60_000) / 1_000);
  return `${minutes}m ${seconds}s`;
}

// "How long ago" labels.

/** Compact, from unix milliseconds: "12s ago", "3m ago", "30h ago". */
function formatRelativeTime(timestamp: number): string {
  const seconds = Math.floor((Date.now() - timestamp) / 1000);
  if (seconds < 60) return `${seconds}s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  return `${Math.floor(seconds / 3600)}h ago`;
}

/** Spelled out, from unix seconds: "just now", "2 minutes ago". */
function formatUpdateRelativeTime(
  unixSeconds: number,
  now = Date.now(),
): string {
  const elapsedSeconds = Math.max(0, Math.round(now / 1000 - unixSeconds));
  if (elapsedSeconds < 5) return "just now";
  if (elapsedSeconds < 60) return `${elapsedSeconds} seconds ago`;
  const elapsedMinutes = Math.floor(elapsedSeconds / 60);
  return `${elapsedMinutes} ${textFormatService.plural(elapsedMinutes, "minute")} ago`;
}

export const timeFormatService = {
  formatIsoDateTime,
  formatTimestampString,
  formatUnixDateTime,
  formatUnixDate,
  formatMonthDayTime,
  formatUpdateTime,
  formatUtcDateTime,
  formatUptime,
  formatServerUptime,
  formatElapsed,
  formatRelativeTime,
  formatUpdateRelativeTime,
};
