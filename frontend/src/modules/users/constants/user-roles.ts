import type { UserRole } from "@/modules/users/models/user.ts";
import type { RbacScope } from "@/modules/permissions/models/rbac.ts";

// Every base role the application supports (mirrors the UserRole type).
export const USER_ROLES: UserRole[] = ["admin"];

// ID of the built-in admin permission role. The base "admin" role already
// stands for it in the user role picker.
export const ADMIN_ROLE_ID = "admin";

// ID of the built-in member role. It is never bound: the server applies it to
// every non-admin without another platform role, so the picker offers it as a
// base role.
export const MEMBER_ROLE_ID = "member";

export const DEFAULT_USER_ROLE: UserRole = "";

// Scope at which custom roles are bound from the user directory.
export const PLATFORM_SCOPE: RbacScope = { kind: "platform" };

/** The longest name the server accepts. */
export const MAX_DISPLAY_NAME_LENGTH = 80;

/** The most addresses the server answers in one request. */
export const NAMES_PER_REQUEST = 100;
