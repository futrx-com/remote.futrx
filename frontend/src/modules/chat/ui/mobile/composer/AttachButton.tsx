import { Pressable } from "react-native";
import { Paperclip } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

export function AttachButton({
  disabled,
  onPress,
}: {
  disabled: boolean;
  onPress: () => void;
}) {
  const t = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel="Attach file"
      accessibilityState={{ disabled }}
      disabled={disabled}
      hitSlop={3}
      onPress={onPress}
      className="w-9 h-10 items-center justify-center active:opacity-60"
      style={{ opacity: disabled ? 0.48 : 1 }}
    >
      <Paperclip size={16} color={t.muted} />
    </Pressable>
  );
}
