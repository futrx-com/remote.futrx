import { Pressable, Text, View } from "react-native";
import { Check, Star } from "@/core/ui/mobile/icons";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

export function ModelPickerRow({
  label,
  provider,
  providerLabel,
  selected,
  starred,
  onChoose,
  onToggleStar,
}: {
  label: string;
  provider: string;
  providerLabel: string;
  selected: boolean;
  starred: boolean;
  onChoose: () => void;
  onToggleStar: () => void;
}) {
  const t = useTheme();
  const Star_ = starred ? Check : Star;
  return (
    <View
      className="flex-row items-center rounded-md px-2 min-h-[48px]"
      style={{ backgroundColor: selected ? t.tint : undefined }}
    >
      <Pressable
        accessibilityRole="button"
        accessibilityState={{ selected }}
        className="flex-1 gap-1 py-1"
        onPress={onChoose}
      >
        <Text className="font-medium text-[13px]" style={{ color: t.bright }}>
          {label}
        </Text>
        <View className="flex-row items-center gap-1">
          <ProviderIcon provider={provider} className="h-3 w-3 text-ink-300" />
          <Text className="font-sans text-xs" style={{ color: t.muted }}>
            {providerLabel}
          </Text>
        </View>
      </Pressable>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={"Favorite " + label}
        accessibilityState={{ selected: starred }}
        hitSlop={3}
        onPress={onToggleStar}
        className="w-9 h-10 items-center justify-center active:opacity-60"
      >
        <Star_ size={16} color={t.muted} />
      </Pressable>
    </View>
  );
}
