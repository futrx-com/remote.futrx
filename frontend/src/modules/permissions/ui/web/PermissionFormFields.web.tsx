import { useId } from "preact/hooks";
import { usePermissionAccountTargets } from "@/modules/permissions/hooks/web/usePermissionAccountTargets.web.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { RbacScopeKind } from "@/modules/permissions/models/web/rbac.web.ts";
import { Select } from "@/core/ui/web/Select.web.tsx";

const SELECT_CLASS = "h-9 text-[13px]";

export const INPUT_CLASS =
  "h-9 px-2.5 rounded border border-line bg-inset text-[13px] text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50";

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
  const accountListId = useId();
  const accounts = usePermissionAccountTargets(kind);
  return (
    <>
      <Select
        value={kind}
        onChange={(value) => onKindChange(value as RbacScopeKind)}
        disabled={offered.length === 0}
        class={SELECT_CLASS}
        ariaLabel="Scope"
        options={offered.map((offeredKind) => ({
          value: offeredKind,
          label: offeredKind,
        }))}
      />
      {kind === "provider-account" && (
        <>
          <input
            list={accountListId}
            value={projectId}
            onInput={(e) =>
              onProjectChange((e.target as HTMLInputElement).value)
            }
            class={INPUT_CLASS}
            aria-label="Provider account"
            placeholder="provider:account-id or provider:default"
            spellcheck={false}
          />
          <datalist id={accountListId}>
            {accounts.map((account) => (
              <option value={account.scope.id}>
                {account.provider}: {account.label}
              </option>
            ))}
          </datalist>
        </>
      )}
      {kind === "project" && (
        <Select
          value={projectId}
          onChange={onProjectChange}
          class={SELECT_CLASS}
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
