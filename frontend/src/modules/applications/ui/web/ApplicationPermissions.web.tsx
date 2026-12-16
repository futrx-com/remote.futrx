import { useApplicationPresentation } from "@/modules/applications/hooks/web/useApplicationPresentation.web.ts";
import { useId } from "preact/hooks";
import type { AppApplication } from "@/modules/applications/models/application.ts";

/** Read-only list of the permissions an application declares; nothing when it declares none. */
export function ApplicationPermissions({
  application,
  class: className = "",
}: {
  application: AppApplication | undefined;
  class?: string;
}) {
  const { describePermissions } = useApplicationPresentation();
  const headingId = `app-permissions-${useId()}`;
  const rows = describePermissions(application);
  if (rows.length === 0) return null;
  return (
    <section aria-labelledby={headingId} class={`space-y-1.5 ${className}`}>
      <h4 id={headingId} class="text-xs font-medium text-ink-300">
        Permissions
      </h4>
      <ul class="space-y-1.5">
        {rows.map((row) => (
          <li
            key={row.key}
            class="rounded border border-line bg-tint px-2.5 py-1.5"
          >
            <div class="flex flex-wrap items-center gap-x-2 gap-y-0.5">
              <span class="text-[12px] text-ink-100">{row.description}</span>
              <span class="rounded bg-tint-strong px-1.5 text-[11px] text-ink-300">
                {row.scopeLabel}
              </span>
            </div>
            <code
              class="block break-all font-mono text-[11px] text-ink-400"
              title={row.key}
            >
              {row.key}
            </code>
            {row.note && <p class="text-[11px] text-ink-300">{row.note}</p>}
          </li>
        ))}
      </ul>
    </section>
  );
}
