import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type {
  RbacAssignment,
  RbacAssignmentInput,
  RbacAssignmentTarget,
  RbacDefinition,
} from "@/modules/permissions/models/web/rbac.web.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/web/usePermissionEditor.web.ts";
import { useConfirm } from "@/core/hooks/web/useConfirm.web.ts";
import { AddAssignmentForm } from "@/modules/permissions/ui/web/AddAssignmentForm.web.tsx";
import {
  INERT_PERMISSION_LABEL,
  PERMISSIONS_EMPTY_COPY,
} from "@/modules/permissions/constants/web/permissions.web.ts";
import {
  EffectBadge,
  PermissionBadge,
  PermissionsRow,
  ScopeBadge,
} from "@/modules/permissions/ui/web/PermissionsPrimitives.web.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.web.tsx";
import { Section } from "@/core/ui/web/Section.web.tsx";
import { EmptyState } from "@/core/ui/web/EmptyState.web.tsx";

export function AssignmentsList({
  assignments,
  definitions,
  projects,
  loading,
  onAdd,
  onRemove,
}: {
  assignments: RbacAssignment[];
  definitions: RbacDefinition[];
  projects: ProjectMeta[];
  loading: boolean;
  onAdd: (input: RbacAssignmentInput) => Promise<void>;
  onRemove: (target: RbacAssignmentTarget) => Promise<void>;
}) {
  const confirm = useConfirm();
  const { branches } = usePermissionEditor();

  const remove = async (assignment: RbacAssignment) => {
    await confirm({
      title: "Remove assignment",
      description: "The user loses this permission setting immediately.",
      message: `${assignment.userEmail} — ${assignment.effect} ${assignment.permission} will be removed.`,
      confirmLabel: "Remove",
      pendingLabel: "Removing…",
      tone: "danger",
      action: () =>
        onRemove({
          userEmail: assignment.userEmail,
          permission: assignment.permission,
          scope: assignment.scope,
        }),
    });
  };

  return (
    <Section
      padded
      title="Assignments"
      description="Permissions granted or denied directly to a user."
      loading={loading}
    >
      <AddAssignmentForm
        definitions={definitions}
        projects={projects}
        onAdd={onAdd}
      />
      {assignments.length === 0 ? (
        <EmptyState text={PERMISSIONS_EMPTY_COPY.assignments} compact />
      ) : (
        assignments.map((assignment) => (
          <PermissionsRow key={assignment.id}>
            <span
              class="text-[12.5px] text-ink-50 truncate"
              title={assignment.userEmail}
            >
              {assignment.userEmail}
            </span>
            <span
              class="font-mono text-[12px] text-ink-200 truncate"
              title={assignment.permission}
            >
              {assignment.permission}
            </span>
            <EffectBadge effect={assignment.effect} />
            <ScopeBadge scope={assignment.scope} />
            {branches.isInert(definitions, assignment.permission) && (
              <PermissionBadge tone="neutral">
                {INERT_PERMISSION_LABEL}
              </PermissionBadge>
            )}
            <div class="ml-auto flex items-center gap-1">
              <RemoveButton
                onClick={() => void remove(assignment)}
                label="Remove assignment"
                title="Remove"
              />
            </div>
          </PermissionsRow>
        ))
      )}
    </Section>
  );
}
