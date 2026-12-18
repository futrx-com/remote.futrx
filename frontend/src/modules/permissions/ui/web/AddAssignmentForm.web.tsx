import type { SyntheticEvent } from "react";
import { useState } from "react";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type {
  RbacAssignmentInput,
  RbacDefinition,
  RbacEffect,
  RbacScopeKind,
} from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { Select } from "@/core/ui/web/Select.web.tsx";
import {
  INPUT_CLASS,
  SELECT_CLASS,
  ScopeFields,
} from "@/modules/permissions/ui/web/PermissionFormFields.web.tsx";

export function AddAssignmentForm({
  definitions,
  projects,
  onAdd,
}: {
  definitions: RbacDefinition[];
  projects: ProjectMeta[];
  onAdd: (input: RbacAssignmentInput) => Promise<void>;
}) {
  const { forms: permissionForms } = usePermissionEditor();
  const [userEmail, setUserEmail] = useState("");
  const [permission, setPermission] = useState("");
  const [effect, setEffect] = useState<RbacEffect>("allow");
  const [scopeKind, setScopeKind] = useState<RbacScopeKind>("platform");
  const [projectId, setProjectId] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const offered = permissionForms.scopeKindsForPermission(
    definitions,
    permission,
  );
  const kind = permissionForms.effectiveScopeKind(offered, scopeKind);

  const submit = async (e: SyntheticEvent) => {
    e.preventDefault();
    const result = permissionForms.validateAssignment(
      { userEmail, permission, effect, scopeKind: kind, projectId },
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
    <form
      onSubmit={submit}
      className="rounded-md border border-line bg-tint p-2.5 space-y-2"
    >
      <div className="grid gap-2 sm:grid-cols-2 items-center">
        <input
          type="email"
          value={userEmail}
          onInput={(e) => setUserEmail((e.target as HTMLInputElement).value)}
          placeholder="someone@example.com"
          spellCheck={false}
          autoComplete="off"
          className={INPUT_CLASS}
        />
        <Select
          value={permission}
          onChange={setPermission}
          className={`${SELECT_CLASS} font-mono`}
          ariaLabel="Permission"
          placeholder="Choose permission…"
          options={definitions.map((definition) => ({
            value: definition.key,
            label: definition.key,
          }))}
        />
        <Select
          value={effect}
          onChange={(value) => setEffect(value as RbacEffect)}
          className={SELECT_CLASS}
          ariaLabel="Effect"
          options={[
            { value: "allow", label: "allow" },
            { value: "deny", label: "deny" },
          ]}
        />
        <ScopeFields
          offered={offered}
          kind={kind}
          projectId={projectId}
          projects={projects}
          onKindChange={setScopeKind}
          onProjectChange={setProjectId}
        />
        <button
          type="submit"
          disabled={submitting}
          className="btn btn-primary btn-sm disabled:opacity-50"
        >
          {submitting ? "Saving…" : "Set assignment"}
        </button>
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </form>
  );
}
