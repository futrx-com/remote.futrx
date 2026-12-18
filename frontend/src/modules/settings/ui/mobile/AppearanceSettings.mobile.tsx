import { View } from "react-native";
import { Button, Div, Ico, Span } from "@/core/ui/mobile/Dom";
import type { AppearanceTheme } from "@/modules/settings/models/settings";

const options = [
  {
    id: "system",
    label: "System",
    background: "#101114",
    foreground: "#939399",
  },
  { id: "dark", label: "Dark", background: "#101114", foreground: "#414149" },
  { id: "light", label: "Light", background: "#e9ebed", foreground: "#d9d9df" },
] as const;

export function AppearanceSettings({
  theme,
  busy,
  onSelect,
}: {
  theme: string;
  busy: boolean;
  onSelect: (theme: AppearanceTheme) => void;
}) {
  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line bg-tint px-4 py-3">
        <Div className="mt-0.5 grid h-8 w-8 place-items-center rounded-control bg-tint text-ink-300">
          <Ico name="Monitor" className="h-4 w-4" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Span className="text-[14.5px] font-semibold text-ink-50">
            Color theme
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            Choose a theme or follow your device setting.
          </Span>
        </Div>
      </Div>
      <Div className="flex gap-2 p-4">
        {options.map(({ id, label, background, foreground }) => (
          <Button
            key={id}
            className={`min-w-0 flex-1 gap-2 rounded-[10px] border p-2 text-xs font-medium text-ink-200 ${id === theme ? "border-accent-blue bg-accent-blue/10" : "border-line-strong"}`}
            accessibilityState={{ selected: id === theme }}
            disabled={busy}
            onClick={() => onSelect(id)}
          >
            <View
              className="h-10 overflow-hidden rounded-md"
              style={{ backgroundColor: background }}
            >
              {id === "system" && (
                <View
                  className="absolute inset-y-0 right-0 w-1/2"
                  style={{ backgroundColor: "#e9ebed" }}
                />
              )}
              <View
                className="mx-1.5 mt-1.5 h-2 rounded-sm"
                style={{ backgroundColor: foreground }}
              />
              <View
                className="mx-1.5 mt-1.5 h-1.5 w-1/2 rounded-sm"
                style={{ backgroundColor: foreground }}
              />
            </View>
            <Div className="flex items-center gap-1">
              <Span className="flex-1">{label}</Span>
              {id === theme && (
                <Ico name="Check" className="h-3.5 w-3.5 text-accent-blue" />
              )}
            </Div>
          </Button>
        ))}
      </Div>
    </Div>
  );
}
