import { View } from "react-native";
import type { ReactNode } from "react";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { Glyph } from "@/core/ui/mobile/Controls";

/** A bordered box with a header. */
export function Section({
  title,
  description,
  icon,
  loading,
  action,
  compact = false,
  padded = false,
  children,
}: {
  title: string;
  description?: string;
  icon?: Glyph;
  loading?: boolean;
  action?: ReactNode;
  /** The small, tinted style for dense stacks of boxes. */
  compact?: boolean;
  /** Space and pad the children; otherwise they sit flush with the border. */
  padded?: boolean;
  children: ReactNode;
}) {
  if (compact) {
    return (
      <Div className="overflow-hidden rounded-md border border-line bg-tint">
        <Div className="border-b border-line px-3 py-2">
          <Span
            accessibilityRole="header"
            className="text-[11.5px] font-semibold uppercase tracking-wide text-ink-300"
          >
            {title}
          </Span>
        </Div>
        <Div className="p-2.5">{children}</Div>
      </Div>
    );
  }

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div
        className={`flex border-b border-line px-4 py-3 ${description ? "items-start gap-3" : "items-center gap-2"}`}
      >
        {icon && <Ico name={icon} className="h-4 w-4 text-ink-300" />}
        <View className="min-w-0 flex-1 flex-col">
          <Span
            accessibilityRole="header"
            className={`${description ? "text-[14.5px]" : "text-[14px]"} font-semibold text-ink-50`}
          >
            {title}
          </Span>
          {!!description && (
            <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
              {description}
            </Span>
          )}
        </View>
        {action}
        {loading && <Ico name="Loader" className="mt-2 h-4 w-4 text-ink-300" />}
      </Div>
      {padded ? <Div className="gap-3 p-3">{children}</Div> : children}
    </Div>
  );
}
