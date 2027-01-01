import { Key } from "@/core/ui/web/icons.tsx";
import { useVariableReview } from "@/modules/projects/hooks/useVariableReview.ts";

/** Link each project to its Variables and Secrets settings. */
export function VariableReviewNotice({
  email,
  onOpen,
  compact,
}: {
  email: string;
  onOpen: (projectId: string) => void;
  compact?: boolean;
}) {
  const { projects, dismiss } = useVariableReview(email);
  const first = projects[0];
  if (!first) return null;

  if (compact) {
    return (
      <button
        type="button"
        onClick={() => onOpen(first.projectId)}
        aria-label="Review your variables"
        title="Review your variables"
        className="pressable grid size-8 flex-none place-items-center rounded-lg border border-line bg-raised text-ink-50 hover:bg-tint-strong"
      >
        <Key className="size-4" aria-hidden="true" />
      </button>
    );
  }
  return (
    <section
      aria-label="Review your variables"
      className="mx-3 mb-2 flex-none rounded-panel border border-line bg-raised p-3.5"
    >
      <h2 className="flex items-center gap-2 text-sm font-semibold text-ink-50">
        <Key className="h-4 w-4 flex-none" aria-hidden="true" />
        Review your variables
      </h2>
      <p className="mt-1 text-xs leading-4 text-ink-300">
        Agents can still read your variables. Move sensitive credentials to
        Secrets one at a time. Use a new name, test the change, then remove the
        old variable.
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
            </button>
          </li>
        ))}
      </ul>
      <button
        type="button"
        onClick={() => void dismiss()}
        className="pressable mt-2 h-8 w-full rounded-full text-xs font-medium text-ink-300 hover:bg-tint-strong hover:text-ink-50 max-md:h-11"
      >
        Dismiss
      </button>
    </section>
  );
}
