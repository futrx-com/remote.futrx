import { useState } from "react";
import {
  Modal,
  Platform,
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
  type ViewStyle,
} from "react-native";
import { Search } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useAvailableSkills } from "@/modules/chat/hooks/useAvailableSkills";
import { useFilteredSkills } from "@/modules/chat/hooks/useFilteredSkills";
import { useSkillState } from "@/modules/chat/hooks/useSkillState";
import { useSkillCommands } from "@/modules/chat/hooks/useSkillCommands";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";

export function SkillPicker({
  state: s,
  skills,
  panelStyle,
  close,
}: {
  state: WorkspaceState;
  skills: ReturnType<typeof useAvailableSkills>;
  panelStyle: ViewStyle;
  close: () => void;
}) {
  const t = useTheme();
  const commands = useSkillCommands();
  const [query, setQuery] = useState("");
  const filtered = useFilteredSkills(skills.skills, query);
  const skillState = useSkillState(
    s.provider,
    s.selectedSkills,
    s.loadedSkills,
  );
  const providerName =
    s.providerOptions.find((item) => item.value === s.provider)?.label ||
    s.provider;
  const searchLabel = `Search ${providerName} skills`;
  const title = { color: t.text, fontSize: 13, lineHeight: 20 };
  const description = {
    color: t.muted,
    fontSize: 12,
    lineHeight: 16,
    marginTop: 2,
  };
  return (
    <Modal transparent animationType="fade" onRequestClose={close}>
      <Pressable
        className="absolute inset-0"
        accessibilityLabel="Dismiss skills"
        onPress={close}
      />
      <View
        className="absolute rounded-xl border overflow-hidden"
        style={panelStyle}
      >
        <View className="border-b p-2" style={{ borderColor: t.line }}>
          <View
            className="flex-row items-center h-10 gap-2 rounded-lg border px-2.5"
            style={{ backgroundColor: t.app, borderColor: t.composerEdge }}
          >
            <Search size={14} color={t.subtle} />
            <TextInput
              autoFocus
              accessibilityLabel={searchLabel}
              placeholder={searchLabel}
              placeholderTextColor={t.faint}
              value={query}
              onChangeText={setQuery}
              className="flex-1 p-0 outline-none"
              style={{
                ...title,
                ...Platform.select({
                  web: { outlineWidth: 0 },
                }),
              }}
            />
          </View>
        </View>
        <ScrollView
          keyboardShouldPersistTaps="handled"
          contentContainerStyle={{ padding: 6, gap: 2 }}
        >
          {skills.error || skills.loading || !filtered.length ? (
            <Text
              className="p-3"
              style={{
                ...description,
                color: skills.error ? t.error : t.subtle,
              }}
            >
              {skills.error ||
                (skills.loading
                  ? "Loading skills..."
                  : skills.skills.length
                    ? "No matching skills"
                    : `No ${providerName} skills registered`)}
            </Text>
          ) : (
            filtered.map((skill) => {
              const state = skillState(skill);
              return (
                <Pressable
                  key={`${skill.source}:${skill.name}`}
                  accessibilityRole="button"
                  disabled={!!state || s.busy || s.running}
                  className="rounded-lg px-2.5 py-2"
                  style={({ pressed }) => ({
                    opacity: state ? 0.6 : 1,
                    backgroundColor: pressed ? t.tint : "transparent",
                  })}
                  onPress={() =>
                    void s.run(async () => {
                      await s.setSelectedSkills([
                        ...s.selectedSkills,
                        commands.select(skill, s.provider),
                      ]);
                      close();
                    })
                  }
                >
                  <View className="flex-row items-center gap-2">
                    <Text
                      numberOfLines={1}
                      className="font-medium shrink"
                      style={title}
                    >
                      {skill.name}
                    </Text>
                    {!!skill.source && (
                      <Text
                        className="rounded px-1.5 py-0.5 uppercase"
                        style={{
                          color: t.subtle,
                          fontSize: 10,
                          lineHeight: 15,
                          backgroundColor: t.tint,
                        }}
                      >
                        {skill.source}
                      </Text>
                    )}
                    {state && (
                      <Text
                        className="ml-auto rounded px-1.5 py-0.5"
                        style={{
                          color: t.link,
                          fontSize: 10,
                          backgroundColor: t.accentRing,
                        }}
                      >
                        {state === "loaded" ? "Loaded" : "Selected"}
                      </Text>
                    )}
                  </View>
                  {!!skill.description && (
                    <Text numberOfLines={2} style={description}>
                      {skill.description}
                    </Text>
                  )}
                </Pressable>
              );
            })
          )}
        </ScrollView>
      </View>
    </Modal>
  );
}
