import { Pressable, Text, View } from "react-native";
import { X } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import type { SelectedSkill } from "@/modules/chat/models/chat";

export function SelectedSkillChips({
  skills,
  disabled,
  onRemove,
}: {
  skills: SelectedSkill[];
  disabled: boolean;
  onRemove: (skill: SelectedSkill) => void;
}) {
  const t = useTheme();
  if (!skills.length) return null;
  return (
    <View className="flex-row flex-wrap gap-1.5 pb-1.5">
      {skills.map((skill) => (
        <View
          key={`${skill.provider}:${skill.source}:${skill.name}`}
          className="flex-row items-center gap-1 rounded-lg border pl-2.5"
          style={{ borderColor: t.accentBorder, backgroundColor: t.accentRing }}
        >
          <Text
            numberOfLines={1}
            className="shrink font-medium"
            style={{ color: t.link, fontSize: 12 }}
          >
            {skill.name}
          </Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel={`Remove skill ${skill.name}`}
            disabled={disabled}
            hitSlop={4}
            onPress={() => onRemove(skill)}
            className="w-8 h-8 items-center justify-center active:opacity-60"
            style={{ opacity: disabled ? 0.48 : 1 }}
          >
            <X size={14} color={t.link} />
          </Pressable>
        </View>
      ))}
    </View>
  );
}
