import {
  formatBytesShort,
  formatBytes,
  formatBytesRounded,
} from "@/core/services/web/bytes.web.ts";

const bytes = { formatBytesShort, formatBytes, formatBytesRounded };

export function useBytes() {
  return bytes;
}
