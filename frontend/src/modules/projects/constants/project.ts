/**
 * Mirrors backend project.MaxSlugLen so the create-project preview matches
 * what the server will actually create.
 */
export const PROJECT_MAX_SLUG_LEN = 32;

/** Lifetimes offered when creating a public preview link. */
export const PROJECT_SHARE_TTL_OPTIONS = [
  { hours: 1, label: "1 hour" },
  { hours: 24, label: "24 hours" },
  { hours: 168, label: "7 days" },
] as const;

export const PROJECT_SHARE_DEFAULT_TTL_HOURS = 24;

/** In-container platform listeners that must never be offered as public previews. */
export const PROJECT_RESERVED_PREVIEW_PORTS = {
  agentBrowser: 6080,
  browserDevtools: 9222,
} as const;
