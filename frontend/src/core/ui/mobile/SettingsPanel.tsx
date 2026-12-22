import { View } from "react-native";
import type { ReactNode } from "react";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { Glyph } from "@/core/ui/mobile/Controls";

export function SettingsPanel({
  title,
  icon,
  description,
  actions,
  children,
}: {
  title: string;
  icon: Glyph;
  description?: string;
  actions?: ReactNode;
  children?: ReactNode;
}) {
  return (
    <Div className="overflow-hidden rounded-card border border-line-strong bg-surface">
      <Div
        className={`flex items-start gap-3 bg-tint px-4 py-3 ${children ? "border-b border-line" : ""}`}
      >
        <Div className="grid h-8 w-8 place-items-center rounded-control bg-tint-strong text-ink-200">
          <Ico name={icon} className="h-4 w-4" />
        </Div>
        <View className="min-w-0 flex-1 flex-col">
          <Span
            accessibilityRole="header"
            className="text-[14.5px] font-semibold text-ink-50"
          >
            {title}
          </Span>
          {!!description && (
            <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
              {description}
            </Span>
          )}
        </View>
        {actions}
      </Div>
      {children}
    </Div>
  );
}

export function SettingsFields({
  fields,
}: {
  fields: [string, string | number][];
}) {
  return (
    <Div className="flex flex-wrap">
      {fields.map(([label, value]) => (
        <View
          key={label}
          className="w-full gap-1 border-b border-line px-4 py-3 sm:w-1/2"
        >
          <Span className="text-xs text-ink-400">{label}</Span>
          <Span className="text-[13px] text-ink-100">{value}</Span>
        </View>
      ))}
    </Div>
  );
}
