import { createContext } from "react";
import type { PermissionLookup } from "@/modules/permissions/models/rbacPorts.ts";

export const PermissionLookupContext = createContext<PermissionLookup | null>(
  null,
);
