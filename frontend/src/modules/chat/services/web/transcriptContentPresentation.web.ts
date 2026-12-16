import { formatBytesShort } from "@/core/services/web/bytes.web.ts";

export function fullResponseErrorMessage(cause: unknown): string {
  if (cause instanceof Error && cause.message) return cause.message;
  if (typeof cause === "string" && cause.trim()) return cause;
  return "Failed to load the full response.";
}

export function fullResponseLabel(loading: boolean, bytes?: number): string {
  if (loading) return "Loading full response…";
  return `Load full response${bytes ? ` (${formatBytesShort(bytes, { roundKilobytesUp: true })})` : ""}`;
}
