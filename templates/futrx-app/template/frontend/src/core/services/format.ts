// Dates and numbers the way the user's own device writes them.
const DAY = 86_400_000;

export function dayName(value: string | Date, now = new Date()): string {
  const date = new Date(value);
  const start = (day: Date) => new Date(day.getFullYear(), day.getMonth(), day.getDate()).getTime();
  const days = Math.round((start(date) - start(now)) / DAY);
  if (Math.abs(days) <= 1) {
    const text = new Intl.RelativeTimeFormat(undefined, { numeric: "auto" }).format(days, "day");
    return text.charAt(0).toUpperCase() + text.slice(1);
  }
  return date.toLocaleDateString(undefined, { weekday: "short", month: "short", day: "numeric", ...(date.getFullYear() === now.getFullYear() ? {} : { year: "numeric" }) });
}

export const time = (value: string | Date) => new Date(value).toLocaleTimeString(undefined, { hour: "numeric", minute: "2-digit" });
export const moment = (value: string | Date) => `${dayName(value)}, ${time(value)}`;
export const amount = (value: number, digits = 1) => value.toLocaleString(undefined, { maximumFractionDigits: digits });

export function fileSize(bytes: number): string {
  const units = ["B", "KB", "MB", "GB"];
  let size = bytes;
  let unit = 0;
  while (size >= 1000 && unit < units.length - 1) {
    size /= 1000;
    unit += 1;
  }
  return `${amount(size, size < 10 && unit ? 1 : 0)} ${units[unit]}`;
}
