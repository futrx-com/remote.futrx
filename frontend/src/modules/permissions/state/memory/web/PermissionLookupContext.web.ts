import { createContext } from "preact";
import type { PermissionLookup } from "@/modules/permissions/models/web/rbacPorts.web.ts";

export const PermissionLookupContext = createContext<PermissionLookup | null>(
  null,
);
