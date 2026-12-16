export const DEFAULT_PERMISSION_CATEGORY = "general";

/** Branch ids whose name reads better than the raw key segment. */
export const PERMISSION_BRANCH_LABELS: Record<string, string> = {
  app: "Applications",
};

/** Keys under this prefix come from installed applications and can outlive them. */
export const APPLICATION_PERMISSION_PREFIX = "app.";

export const INERT_PERMISSION_LABEL = "Application not installed";
export const INERT_PERMISSION_HINT =
  "No installed application defines this permission, so it has no effect. It can be removed.";

export const PERMISSION_BASELINE_LABELS: Record<string, string> = {
  none: "no default access",
  admin: "administrators by default",
  "project-member": "project members by default",
  authenticated: "everyone by default",
};

// Form limits mirror the existing permission API contract.
export const ROLE_NAME_MAX = 80;
export const ROLE_DESCRIPTION_MAX = 500;

export const PERMISSIONS_EMPTY_COPY = {
  roles: "No roles yet.",
  assignments: "No assignments yet.",
  bindings: "No role bindings yet.",
  definitions: "No permissions registered.",
} as const;
