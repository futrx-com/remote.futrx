// Byte sizes. The styles differ on purpose: each keeps what its screens show.

const UNITS = ["B", "KB", "MB", "GB", "TB", "PB"];

/** Resource readouts: up to two decimals ("1.50 KB"), "—" when unknown. */
export function formatBytes(value?: number): string {
  if (value == null || !isFinite(value)) return "—";
  if (value < 1024) return `${value} B`;
  let scaled = value / 1024;
  let unit = 1;
  while (scaled >= 1024 && unit < UNITS.length - 1) {
    scaled /= 1024;
    unit++;
  }
  return `${scaled.toFixed(scaled < 10 ? 2 : scaled < 100 ? 1 : 0)} ${UNITS[unit]}`;
}

/** Server dashboard: at most one decimal ("1.5 KB"), "0 B" when empty. */
export function formatBytesRounded(value: number): string {
  if (!Number.isFinite(value) || value <= 0) return "0 B";
  const unit = Math.min(
    Math.floor(Math.log(value) / Math.log(1024)),
    UNITS.length - 1,
  );
  const amount = value / 1024 ** unit;
  return `${amount >= 10 || unit === 0 ? amount.toFixed(0) : amount.toFixed(1)} ${UNITS[unit]}`;
}

/** Inline labels: whole kilobytes, and it stops at MB. */
export function formatBytesShort(
  bytes: number,
  {
    byteSeparator = " ",
    roundKilobytesUp = false,
  }: { byteSeparator?: string; roundKilobytesUp?: boolean } = {},
): string {
  if (bytes < 1024) return `${bytes}${byteSeparator}B`;
  if (bytes < 1024 * 1024) {
    const kilobytes = bytes / 1024;
    return `${roundKilobytesUp ? Math.ceil(kilobytes) : kilobytes.toFixed(0)} KB`;
  }
  return `${(bytes / (1024 * 1024)).toFixed(1)} MB`;
}
