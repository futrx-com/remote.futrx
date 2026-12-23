import { useState } from "react";
import { Modal, Pressable, ScrollView, Text, View } from "react-native";
import {
  Brain,
  Check,
  ChevronDown,
  Cpu,
  Lock,
  MessageSquare,
  ShieldCheck,
} from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useMenuAnchor } from "@/modules/chat/hooks/useMenuAnchor";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

const icons: Record<string, typeof Brain> = {
  Thinking: Brain,
  Speed: Cpu,
  Mode: MessageSquare,
  Approvals: ShieldCheck,
  Sandbox: Lock,
};

/** One button per execution setting, and the menu that changes it. */
export function ComposerExecutionControls({
  state: s,
}: {
  state: WorkspaceState;
}) {
  const t = useTheme();
  const { open, panelStyle } = useMenuAnchor();
  const [selected, setSelected] = useState("");
  const [details, setDetails] = useState<string[]>([]);
  const setting = s.executionSettings.find((item) => item.label === selected);
  const rowTitle = { color: t.text, fontSize: 13, lineHeight: 20 };
  const description = {
    color: t.muted,
    fontSize: 12,
    lineHeight: 16,
    marginTop: 2,
  };
  function close() {
    setSelected("");
    setDetails([]);
  }
  return (
    <View className="flex-row flex-wrap items-center max-w-full">
      {s.executionSettings.map((item, index) => {
        const Glyph = icons[item.label];
        return (
          <View key={item.label} className="flex-row items-center">
            {index > 0 && (
              <View
                style={{
                  width: 1,
                  height: 16,
                  marginHorizontal: 5,
                  backgroundColor: t.line,
                }}
              />
            )}
            <Pressable
              accessibilityRole="button"
              accessibilityLabel={item.label + " " + item.summary}
              className="flex-row items-center h-8 gap-1.5 px-2"
              onPress={(event) => open(event, () => setSelected(item.label))}
            >
              {Glyph && <Glyph size={14} color={t.subtle} />}
              <Text
                numberOfLines={1}
                className="font-medium"
                style={{ color: t.muted, fontSize: 12.5, maxWidth: 112 }}
              >
                {item.summary}
              </Text>
              <ChevronDown size={12} color={t.muted} />
            </Pressable>
          </View>
        );
      })}
      {setting && (
        <Modal transparent animationType="fade" onRequestClose={close}>
          <Pressable
            className="absolute inset-0"
            accessibilityLabel="Dismiss execution settings"
            onPress={close}
          />
          <View
            className="absolute rounded-xl border overflow-hidden"
            style={panelStyle("execution")}
          >
            <Text
              className="font-semibold border-b px-3 py-2.5"
              style={{ ...rowTitle, color: t.bright, borderColor: t.line }}
            >
              Execution settings
            </Text>
            <View className="border-b" style={{ borderColor: t.line }}>
              <ScrollView
                horizontal
                showsHorizontalScrollIndicator={false}
                contentContainerStyle={{ padding: 6, gap: 4 }}
              >
                {s.executionSettings.map((item) => {
                  const active = selected === item.label;
                  const color = active ? t.bright : t.muted;
                  const Glyph = icons[item.label];
                  return (
                    <Pressable
                      key={item.label}
                      accessibilityRole="tab"
                      accessibilityState={{ selected: active }}
                      className="flex-row items-center gap-1.5 rounded-md px-2 min-h-9"
                      style={{
                        backgroundColor: active ? t.tintActive : "transparent",
                      }}
                      onPress={() => setSelected(item.label)}
                    >
                      {Glyph && <Glyph size={14} color={color} />}
                      <Text
                        className="font-medium"
                        style={{ color, fontSize: 12, lineHeight: 16 }}
                      >
                        {item.label}
                      </Text>
                    </Pressable>
                  );
                })}
              </ScrollView>
            </View>
            <ScrollView
              key={selected}
              contentContainerStyle={{ padding: 6, gap: 2 }}
            >
              {s.running && (
                <Text className="px-2.5 py-1" style={description}>
                  Available when the current reply finishes.
                </Text>
              )}
              {setting.options.map((option) => (
                <View key={option.value}>
                  <Pressable
                    accessibilityRole="button"
                    accessibilityState={{ selected: option.selected }}
                    className="flex-row items-center gap-3 rounded-lg px-2.5 py-1.5 min-h-11"
                    style={({ pressed }) => ({
                      backgroundColor: option.selected
                        ? t.tintActive
                        : pressed
                          ? t.tint
                          : "transparent",
                      opacity: s.running ? 0.6 : 1,
                    })}
                    disabled={s.busy || s.running}
                    onPress={() => {
                      if (!option.selected) void s.run(option.choose);
                    }}
                  >
                    <View className="flex-1">
                      <Text className="font-medium" style={rowTitle}>
                        {option.label}
                      </Text>
                      {!!option.description && (
                        <Text style={description}>{option.description}</Text>
                      )}
                    </View>
                    {option.selected && <Check size={16} color={t.link} />}
                  </Pressable>
                  {!!option.details?.length && (
                    <View className="px-2.5 pb-1">
                      <Pressable
                        accessibilityRole="button"
                        accessibilityState={{
                          expanded: details.includes(option.value),
                        }}
                        onPress={() =>
                          setDetails((prev) =>
                            prev.includes(option.value)
                              ? prev.filter((value) => value !== option.value)
                              : [...prev, option.value],
                          )
                        }
                      >
                        <Text className="py-1" style={description}>
                          {details.includes(option.value) ? "▾" : "▸"} Details
                        </Text>
                      </Pressable>
                      {details.includes(option.value) &&
                        option.details.map((detail) => (
                          <Text key={detail} style={description}>
                            • {detail}
                          </Text>
                        ))}
                    </View>
                  )}
                </View>
              ))}
            </ScrollView>
          </View>
        </Modal>
      )}
    </View>
  );
}
