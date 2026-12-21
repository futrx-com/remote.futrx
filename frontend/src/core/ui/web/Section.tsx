import type { ReactNode, ComponentType } from "react";
import { Loader } from "@/core/ui/web/icons.tsx";

/** A bordered box with a header. */
export function Section({
  title,
  description,
  Icon,
  loading,
  action,
  compact = false,
  padded = false,
  children,
}: {
  title: string;
  description?: ReactNode;
  Icon?: ComponentType<{ className?: string }>;
  loading?: boolean;
  action?: ReactNode;
  /** The small, tinted style for dense stacks of boxes. */
  compact?: boolean;
  /** Space and pad the children; otherwise they sit flush with the border. */
  padded?: boolean;
  children?: ReactNode;
}) {
  if (compact) {
    return (
      <section className="rounded-md border border-line bg-tint overflow-hidden">
        <header className="px-3 py-2 border-b border-line">
          <h3 className="text-[11.5px] font-semibold uppercase tracking-wide text-ink-300">
            {title}
          </h3>
        </header>
        <div className="p-2.5">{children}</div>
      </section>
    );
  }

  return (
    <section className="rounded-card border border-line bg-surface overflow-hidden">
      <header
        className={`px-4 py-3 flex ${children ? "border-b border-line" : ""} ${description ? "items-start gap-3" : "items-center gap-2"}`}
      >
        {Icon && <Icon className="w-4 h-4 text-ink-300" />}
        <div className="flex-1 min-w-0">
          <h2
            className={`${description ? "text-[14.5px]" : "text-[14px]"} font-semibold text-ink-50`}
          >
            {title}
          </h2>
          {description && (
            <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
              {description}
            </div>
          )}
        </div>
        {action}
        {loading && (
          <Loader className="w-4 h-4 mt-2 text-ink-300 animate-spin" />
        )}
      </header>
      {padded ? <div className="p-3 space-y-3">{children}</div> : children}
    </section>
  );
}
