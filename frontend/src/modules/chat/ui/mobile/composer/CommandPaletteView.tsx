import { Pressable, ScrollView, Text, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import type { RegisteredSkill } from "@/modules/chat/models/skill";

export function CommandPaletteView({
  items,
  loading,
  error,
  onChoose,
}: {
  items: RegisteredSkill[];
  loading: boolean;
  error: string;
  onChoose: (skill: RegisteredSkill) => void;
}) {
  const t = useTheme();
  return (
    <View
      accessibilityLabel="Skill suggestions"
      className="mx-3 mb-2 overflow-hidden rounded-xl border"
      style={{
        backgroundColor: t.raised,
        borderColor: t.line,
        boxShadow: t.shadow,
        maxHeight: 280,
      }}
    >
      <ScrollView keyboardShouldPersistTaps="handled" nestedScrollEnabled>
        {error || loading || !items.length ? (
          <Text
            className="p-3"
            style={{ color: error ? t.error : t.subtle, fontSize: 12 }}
          >
            {error || (loading ? "Loading skills..." : "No skills registered")}
          </Text>
        ) : (
          items.map((skill) => (
            <Pressable
              key={`${skill.source}:${skill.name}`}
              accessibilityRole="button"
              className="px-3 py-2 active:opacity-70"
              onPress={() => onChoose(skill)}
            >
              <Text
                numberOfLines={1}
                className="font-medium"
                style={{ color: t.text, fontSize: 13 }}
              >
                /{(skill.command || skill.name).replace(/^[/$]+/, "")}
              </Text>
              {!!skill.description && (
                <Text
                  numberOfLines={2}
                  style={{ color: t.muted, fontSize: 12, marginTop: 2 }}
                >
                  {skill.description}
                </Text>
              )}
            </Pressable>
          ))
        )}
      </ScrollView>
    </View>
  );
}
