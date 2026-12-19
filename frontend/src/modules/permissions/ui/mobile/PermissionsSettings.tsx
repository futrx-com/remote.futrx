import { usePermissionsView } from "@/modules/permissions/hooks/usePermissionsView.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { PermissionsController } from "@/modules/permissions/hooks/usePermissionAdministration.ts";

import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { AssignmentsList } from "@/modules/permissions/ui/mobile/AssignmentsList.tsx";
import { BindingsList } from "@/modules/permissions/ui/mobile/BindingsList.tsx";
import { DefinitionsList } from "@/modules/permissions/ui/mobile/DefinitionsList.tsx";
import { RolesList } from "@/modules/permissions/ui/mobile/RolesList.tsx";

export function PermissionsSettings({
  permissions,
  projects,
}: {
  permissions: PermissionsController;
  projects: ProjectMeta[];
}) {
  const { permissionsViewState } = usePermissionsView();

  const { loading, loaded, error, definitions, roles, assignments, bindings } =
    permissions;
  const view = permissionsViewState({ loading, error, loaded });

  if (view === "loading") {
    return (
      <Div className="flex items-center gap-2">
        <Ico name="Loader" className="h-4 w-4 text-ink-300" />
        <Span className="text-[13px] text-ink-300">Loading permissions…</Span>
      </Div>
    );
  }

  if (view === "error") {
    return (
      <Div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5">
        <Ico
          name="AlertCircle"
          className="mt-0.5 h-4 w-4 flex-none text-accent-red"
        />
        <Span className="flex-1 text-[13px] text-accent-red">{error}</Span>
      </Div>
    );
  }

  return (
    <Div className="space-y-4">
      <RolesList
        roles={roles}
        bindings={bindings}
        definitions={definitions}
        grantAll
        loading={loading}
        onCreate={permissions.createRole}
        onUpdate={permissions.updateRole}
        onDelete={permissions.deleteRole}
      />
      <AssignmentsList
        assignments={assignments}
        definitions={definitions}
        projects={projects}
        loading={loading}
        onAdd={permissions.addAssignment}
        onRemove={permissions.removeAssignment}
      />
      <BindingsList
        bindings={bindings}
        roles={roles}
        definitions={definitions}
        projects={projects}
        loading={loading}
        onAdd={permissions.addBinding}
        onRemove={permissions.removeBinding}
      />
      <DefinitionsList definitions={definitions} />
    </Div>
  );
}
