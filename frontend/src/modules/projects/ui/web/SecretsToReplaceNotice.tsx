import { Key } from "@/core/ui/web/icons.tsx";
import { useSecretsToReplace } from "@/modules/projects/hooks/useSecretsToReplace.ts";

/** The one notice, above the account row, about keys agents could read before. */
export function SecretsToReplaceNotice({
  signedIn,
  onOpen,
  compact,
}: {
  signedIn: boolean;
  onOpen: (projectId: string) => void;
  compact?: boolean;
}) {
  const { projects, dismiss } = useSecretsToReplace(signedIn);
  const first = projects[0];
  if (!first) return null;

  if (compact) {
    return (
      <button
        type="button"
        onClick={() => onOpen(first.projectId)}
        aria-label="Replace your keys"
        title="Replace your keys"
        className="pressable grid size-8 flex-none place-items-center rounded-lg border border-line bg-raised text-ink-50 hover:bg-tint-strong"
      >
        <Key className="size-4" aria-hidden="true" />
      </button>
    );
  }
  return (
    <section
      aria-label="Replace your keys"
      className="mx-3 mb-2 flex-none rounded-panel border border-line bg-raised p-3.5"
    >
      <h2 className="flex items-center gap-2 text-sm font-semibold text-ink-50">
        <Key className="h-4 w-4 flex-none" aria-hidden="true" />
        Replace your keys
      </h2>
      <p className="mt-1 text-xs leading-4 text-ink-300">
        Remote moved these to the secrets vault. Agents could read them before,
        so create new keys and save them here.
      </p>
      <ul className="mt-2 max-h-40 space-y-1 overflow-y-auto">
        {projects.map((project) => (
          <li key={project.projectId}>
            <button
              type="button"
              onClick={() => onOpen(project.projectId)}
              className="pressable w-full rounded-lg bg-tint px-2.5 py-2 text-left hover:bg-tint-strong"
            >
              <span className="block truncate text-[13px] font-medium text-ink-50">
                {project.name}
              </span>
              <span className="block break-words font-mono text-[11px] leading-4 text-ink-300">
                {project.keys.join(", ")}
              </span>
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        onClick={() => void dismiss()}
        className="pressable mt-2 h-8 w-full rounded-full text-xs font-medium text-ink-300 hover:bg-tint-strong hover:text-ink-50 max-md:h-11"
      >
        Don&apos;t show again
      </button>
    </section>
  );
}
