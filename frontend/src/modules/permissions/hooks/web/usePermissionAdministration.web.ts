import { useEffect, useState } from "preact/hooks";
import { useStore } from "zustand";
import { createPermissionAdministration } from "@/modules/permissions/state/memory/web/permissionAdministration.web.ts";
import type { PermissionAdministrationState } from "@/modules/permissions/models/web/rbac.web.ts";
import type { PermissionAdministrationCommands } from "@/modules/permissions/models/web/permissions.web.ts";

export interface PermissionsController
  extends PermissionAdministrationState, PermissionAdministrationCommands {}

export function usePermissionAdministration(
  enabled: boolean,
): PermissionsController {
  const [{ store, commands }] = useState(createPermissionAdministration);
  const loading = useStore(store, (state) => state.loading);
  const loaded = useStore(store, (state) => state.loaded);
  const definitions = useStore(store, (state) => state.definitions);
  const roles = useStore(store, (state) => state.roles);
  const assignments = useStore(store, (state) => state.assignments);
  const bindings = useStore(store, (state) => state.bindings);
  const error = useStore(store, (state) => state.error);
  const {
    refresh,
    addAssignment,
    removeAssignment,
    addBinding,
    removeBinding,
    createRole,
    updateRole,
    deleteRole,
  } = commands;

  useEffect(() => {
    if (enabled) void refresh();
  }, [enabled, refresh]);

  return {
    loading,
    loaded,
    definitions,
    roles,
    assignments,
    bindings,
    error,
    refresh,
    addAssignment,
    removeAssignment,
    addBinding,
    removeBinding,
    createRole,
    updateRole,
    deleteRole,
  };
}
