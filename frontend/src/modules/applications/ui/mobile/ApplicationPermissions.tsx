import type { AppApplication } from "@/modules/applications/models/application.ts";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

/** Read-only list of the permissions an application declares; nothing when it declares none. */
export function ApplicationPermissions({
  application,
  className = "",
}: {
  application: AppApplication | undefined;
  className?: string;
}) {
  const { describePermissions } = useApplicationPresentation();
  const rows = describePermissions(application);
  if (rows.length === 0) return null;
  return (
    <Div className={`space-y-1.5 ${className}`}>
      <Span
        accessibilityRole="header"
        className="text-xs font-medium text-ink-300"
      >
        Permissions
      </Span>
      <Div className="space-y-1.5">
        {rows.map((row) => (
          <Div
            key={row.key}
            className="rounded border border-line bg-tint px-2.5 py-1.5"
          >
            <Div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
              <Span className="text-[12px] text-ink-100">
                {row.description}
              </Span>
              <Span className="rounded bg-tint-strong px-1.5 text-[11px] text-ink-300">
                {row.scopeLabel}
              </Span>
            </Div>
            <Span className="font-mono text-[11px] text-ink-400">
              {row.key}
            </Span>
            {!!row.note && (
              <Span className="text-[11px] text-ink-300">{row.note}</Span>
            )}
          </Div>
        ))}
      </Div>
    </Div>
  );
}
