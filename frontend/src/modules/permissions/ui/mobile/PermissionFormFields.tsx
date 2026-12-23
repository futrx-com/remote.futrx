import { usePermissionAccountTargets } from "@/modules/permissions/hooks/usePermissionAccountTargets.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { RbacScopeKind } from "@/modules/permissions/models/rbac.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Select } from "@/core/ui/mobile/Select.tsx";

const SELECT_CLASS = "h-9 text-[13px]";

export const INPUT_CLASS =
  "h-9 px-2.5 rounded border border-line bg-inset text-[13px] text-ink-50";

export function ScopeFields({
  offered,
  kind,
  projectId,
  projects,
  onKindChange,
  onProjectChange,
}: {
  offered: RbacScopeKind[];
  kind: RbacScopeKind;
  projectId: string;
  projects: ProjectMeta[];
  onKindChange: (kind: RbacScopeKind) => void;
  onProjectChange: (projectId: string) => void;
}) {
  const accounts = usePermissionAccountTargets(kind);
  return (
    <>
      <Select
        value={kind}
        onChange={(value) => onKindChange(value as RbacScopeKind)}
        disabled={offered.length === 0}
        className={SELECT_CLASS}
        ariaLabel="Scope"
        options={offered.map((offeredKind) => ({
          value: offeredKind,
          label: offeredKind,
        }))}
      />
      {kind === "provider-account" && (
        <Div className="gap-1.5">
          <Input
            value={projectId}
            onChangeText={onProjectChange}
            className={INPUT_CLASS}
            accessibilityLabel="Provider account"
            placeholder="provider:account-id or provider:default"
            autoCapitalize="none"
            autoCorrect={false}
            spellCheck={false}
          />
          {accounts.map((account) => (
            <Button
              key={account.scope.id}
              onClick={() => onProjectChange(account.scope.id ?? "")}
              className="rounded border border-line px-2 py-1"
            >
              <Span className="text-[12px] text-ink-200">
                {account.provider}: {account.label}
              </Span>
            </Button>
          ))}
        </Div>
      )}
      {kind === "project" && (
        <Select
          value={projectId}
          onChange={onProjectChange}
          className={SELECT_CLASS}
          ariaLabel="Project"
          options={[
            { value: "", label: "Choose project…" },
            ...projects.map((project) => ({
              value: project.id,
              label: project.name,
            })),
          ]}
        />
      )}
    </>
  );
}

export { SELECT_CLASS };
