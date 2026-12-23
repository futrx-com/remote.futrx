import { View } from "react-native";
import { useState } from "react";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export function SecurityPreferenceToggle({
  title,
  description,
  checked,
  disabled,
  disabledNote,
  onChange,
}: {
  title: string;
  description: string;
  checked: boolean;
  disabled?: boolean;
  disabledNote?: string;
  onChange: (checked: boolean) => Promise<void>;
}) {
  const [saving, setSaving] = useState(false);
  return (
    <Div className="flex items-start gap-3 rounded-lg border border-line bg-surface p-3.5">
      <View className="min-w-0 flex-1">
        <Span className="text-[14px] font-medium text-ink-50">{title}</Span>
        <Span className="mt-0.5 text-[12.5px] leading-relaxed text-ink-300">
          {description}
        </Span>
        {disabled && !!disabledNote && (
          <Span className="mt-1 text-[11.5px] text-ink-400">
            {disabledNote}
          </Span>
        )}
      </View>
      <Button
        accessibilityRole="switch"
        label={title}
        accessibilityState={{ checked }}
        disabled={disabled || saving}
        onClick={async () => {
          setSaving(true);
          try {
            await onChange(!checked);
          } finally {
            setSaving(false);
          }
        }}
        className={`h-6 w-11 flex-none rounded-full ${checked ? "bg-accent-blue" : "bg-ink-500"}`}
      >
        <Div
          className={`absolute left-0.5 top-0.5 h-5 w-5 rounded-full ${
            checked ? "bg-on-accent" : "bg-white"
          }`}
          style={{ transform: [{ translateX: checked ? 20 : 0 }] }}
        />
      </Button>
    </Div>
  );
}
