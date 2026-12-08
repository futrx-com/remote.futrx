// Absolute dates and times, in the viewer's locale unless the name says UTC.

export function formatIsoDateTime(iso?: string): string {
  if (!iso) return "—";
  return new Date(iso).toLocaleString();
}

/** Like formatIsoDateTime, but shows the raw value if it cannot be parsed. */
export function formatTimestampString(value: string): string {
  const parsed = new Date(value);
  if (Number.isNaN(parsed.getTime())) return value;
  return parsed.toLocaleString();
}

export function formatUnixDateTime(
  unixSeconds?: number,
  missing = "—",
): string {
  if (!unixSeconds || unixSeconds < 0) return missing;
  return new Date(unixSeconds * 1000).toLocaleString();
}

/** Date only: "Jan 5, 2026". */
export function formatUnixDate(unixSeconds: number): string {
  if (!unixSeconds) return "unknown";
  return new Date(unixSeconds * 1000).toLocaleDateString(undefined, {
    month: "short",
    day: "numeric",
    year: "numeric",
  });
}

/** Month, day and time without the year, from unix milliseconds. */
export function formatMonthDayTime(ms: number): string {
  if (!ms) return "";
  return new Date(ms).toLocaleString(undefined, {
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
  });
}

/** As formatMonthDayTime, from unix seconds and with a two-digit hour. */
export function formatUpdateTime(unixSeconds: number): string {
  return new Date(unixSeconds * 1000).toLocaleString([], {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  });
}

/** "YYYY-MM-DD HH:mm" in UTC, from unix milliseconds. */
export function formatUtcDateTime(ms: number): string {
  return new Date(ms).toISOString().replace("T", " ").slice(0, 16);
}
