/**
 * The IANA timezone of the browser sending a prompt, or "" when the browser
 * cannot report one. Every prompt carries it so the agent reads a bare time in
 * the sender's zone; the server validates the name before using it.
 */
export function promptTimeZone(): string {
  try {
    return Intl.DateTimeFormat().resolvedOptions().timeZone || "";
  } catch {
    return "";
  }
}
