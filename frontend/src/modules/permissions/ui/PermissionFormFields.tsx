import { useId } from "preact/hooks";
import { usePermissionAccountTargets } from "@/modules/permissions/hooks/usePermissionAccountTargets.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { RbacScopeKind } from "@/modules/permissions/models/rbac.ts";

const SELECT_CLASS =
  "h-9 px-2 rounded border border-line bg-inset text-[13px] text-ink-50 focus:outline-none focus:border-accent-blue/50";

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
      <select
        value={kind}
        onChange={(e) =>
          onKindChange((e.target as HTMLSelectElement).value as RbacScopeKind)
        }
        disabled={offered.length === 0}
        class={SELECT_CLASS}
        aria-label="Scope"
      >
        {offered.map((offeredKind) => (
          <option key={offeredKind} value={offeredKind}>
            {offeredKind}
          </option>
        ))}
      </select>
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
        <select
          value={projectId}
          onChange={(e) =>
            onProjectChange((e.target as HTMLSelectElement).value)
          }
          class={SELECT_CLASS}
          aria-label="Project"
        >
          <option value="">Choose project…</option>
          {projects.map((project) => (
            <option key={project.id} value={project.id}>
              {project.name}
            </option>
          ))}
        </select>
      )}
    </>
  );
}

export { SELECT_CLASS };
