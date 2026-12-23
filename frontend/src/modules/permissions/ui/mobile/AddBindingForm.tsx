import { useState } from "react";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type {
  RbacBindingInput,
  RbacDefinition,
  RbacRole,
  RbacScopeKind,
} from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Select } from "@/core/ui/mobile/Select.tsx";
import {
  INPUT_CLASS,
  SELECT_CLASS,
  ScopeFields,
} from "@/modules/permissions/ui/mobile/PermissionFormFields.tsx";

export function AddBindingForm({
  roles,
  definitions,
  projects,
  onAdd,
}: {
  roles: RbacRole[];
  definitions: RbacDefinition[];
  projects: ProjectMeta[];
  onAdd: (input: RbacBindingInput) => Promise<void>;
}) {
  const { forms: permissionForms } = usePermissionEditor();
  const [userEmail, setUserEmail] = useState("");
  const [roleId, setRoleId] = useState("");
  const [scopeKind, setScopeKind] = useState<RbacScopeKind>("platform");
  const [projectId, setProjectId] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const offered = permissionForms.scopeKindsForRole(
    definitions,
    roles.find((role) => role.id === roleId),
  );
  const kind = permissionForms.effectiveScopeKind(offered, scopeKind);

  const submit = async () => {
    const result = permissionForms.validateBinding(
      { userEmail, roleId, scopeKind: kind, projectId },
      roles,
      definitions,
    );
    if (!result.ok) {
      setErr(result.message);
      return;
    }
    setErr(null);
    setSubmitting(true);
    try {
      await onAdd(result.input);
      setUserEmail("");
      setProjectId("");
    } catch (cause) {
      setErr((cause as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <Div className="space-y-2 rounded-md border border-line bg-tint p-2.5">
      <Div className="items-stretch gap-2">
        <Input
          keyboardType="email-address"
          value={userEmail}
          onChangeText={setUserEmail}
          placeholder="someone@example.com"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          autoComplete="off"
          className={INPUT_CLASS}
        />
        <Select
          value={roleId}
          onChange={setRoleId}
          className={SELECT_CLASS}
          ariaLabel="Role"
          placeholder="Choose role…"
          options={roles.map((role) => ({ value: role.id, label: role.name }))}
        />
        <ScopeFields
          offered={offered}
          kind={kind}
          projectId={projectId}
          projects={projects}
          onKindChange={setScopeKind}
          onProjectChange={setProjectId}
        />
        <Button
          disabled={submitting}
          onClick={() => void submit()}
          className={`${BTN_PRIMARY} h-8 px-2.5 text-[12.5px]`}
        >
          {submitting ? "Binding…" : "Bind role"}
        </Button>
      </Div>
      {!!roleId && offered.length === 0 && (
        <Span className="text-[11.5px] text-ink-300">
          This role only has rules for applications that are not installed.
        </Span>
      )}
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
