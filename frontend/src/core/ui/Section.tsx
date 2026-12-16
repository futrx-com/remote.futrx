import type { ComponentChildren, ComponentType } from "preact";
import { Loader } from "@/core/ui/icons.tsx";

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
  description?: ComponentChildren;
  Icon?: ComponentType<{ class?: string }>;
  loading?: boolean;
  action?: ComponentChildren;
  /** The small, tinted style for dense stacks of boxes. */
  compact?: boolean;
  /** Space and pad the children; otherwise they sit flush with the border. */
  padded?: boolean;
  children?: ComponentChildren;
}) {
  if (compact) {
    return (
      <section class="rounded-md border border-line bg-tint overflow-hidden">
        <header class="px-3 py-2 border-b border-line">
          <h3 class="text-[11.5px] font-semibold uppercase tracking-wide text-ink-300">
            {title}
          </h3>
        </header>
        <div class="p-2.5">{children}</div>
      </section>
    );
  }

  return (
    <section class="rounded-card border border-line bg-surface overflow-hidden">
      <header
        class={`px-4 py-3 flex ${children ? "border-b border-line" : ""} ${description ? "items-start gap-3" : "items-center gap-2"}`}
      >
        {Icon && <Icon class="w-4 h-4 text-ink-300" />}
        <div class="flex-1 min-w-0">
          <h2
            class={`${description ? "text-[14.5px]" : "text-[14px]"} font-semibold text-ink-50`}
          >
            {title}
          </h2>
          {description && (
            <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
              {description}
            </div>
          )}
        </div>
        {action}
        {loading && <Loader class="w-4 h-4 mt-2 text-ink-300 animate-spin" />}
      </header>
      {padded ? <div class="p-3 space-y-3">{children}</div> : children}
    </section>
  );
}
