import { createContext } from "preact";
import type { PermissionLookup } from "@/modules/rbac/models/rbacPorts.ts";

export const PermissionLookupContext = createContext<PermissionLookup | null>(
  null,
);
