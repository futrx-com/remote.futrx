import { useState } from "react";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type {
  RbacAssignmentInput,
  RbacDefinition,
  RbacEffect,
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

  const submit = async () => {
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
        <Button
          disabled={submitting}
          onClick={() => void submit()}
          className={`${BTN_PRIMARY} h-8 px-2.5 text-[12.5px]`}
        >
          {submitting ? "Saving…" : "Set assignment"}
        </Button>
      </Div>
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
