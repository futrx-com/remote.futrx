import { useContext } from "preact/hooks";
import { PermissionLookupContext } from "@/modules/rbac/state/memory/PermissionLookupContext.ts";
import type { PermissionLookup } from "@/modules/rbac/models/rbacPorts.ts";

/** Reads the PermissionLookup state; components use this instead of the context itself. */
export function usePermissionLookup(): PermissionLookup {
  const lookup = useContext(PermissionLookupContext);
  if (!lookup)
    throw new Error(
      "Permission lookup requires PermissionLookupContext.Provider",
    );
  return lookup;
}
