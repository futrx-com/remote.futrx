import type { ProtectedSecretAuthType } from "@/modules/projects/models/protectedSecret.ts";

/** The server refuses shorter values. */
export const PROTECTED_SECRET_MIN_VALUE_LENGTH = 16;

/** How a site can expect the secret, and the extra name each way needs. */
export const PROTECTED_SECRET_AUTH_METHODS: Record<
  ProtectedSecretAuthType,
  { label: string; name?: { label: string; placeholder: string } }
> = {
  auto: { label: "Automatic" },
  bearer: { label: "Bearer token" },
  basic: {
    label: "Username and password",
    name: { label: "Username", placeholder: "username" },
  },
  header: {
    label: "Custom header",
    name: { label: "Header name", placeholder: "X-API-Key" },
  },
  query: {
    label: "URL parameter",
    name: { label: "Parameter name", placeholder: "api_key" },
  },
};

export const PROTECTED_SECRET_VIEW_ONLY_RULE = "GET /**";
export const PROTECTED_SECRET_EVERYTHING_RULE = "* /**";

/** Ready-made contents for the "Allowed requests" box. */
export const PROTECTED_SECRET_RULE_PRESETS = [
  { label: "View only", rules: PROTECTED_SECRET_VIEW_ONLY_RULE },
  { label: "Everything", rules: PROTECTED_SECRET_EVERYTHING_RULE },
  { label: "Git", rules: "PUSH /owner/repo" },
] as const;
