import {
  formatBytesShort,
  formatBytes,
  formatBytesRounded,
} from "@/core/services/bytes.ts";

const bytes = { formatBytesShort, formatBytes, formatBytesRounded };

export function useBytes() {
  return bytes;
}
