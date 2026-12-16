import { useContext } from "react";
import { Pressable, Text, View } from "react-native";
import * as Icons from "@/core/ui/mobile/icons";
import { ThemeContext } from "@/core/state/memory/mobile/mobileThemeContext";
export { ThemeContext };
export const useTheme = () => useContext(ThemeContext);
export type Glyph = keyof typeof Icons;
export function Icon({
  name,
  size = 16,
  color,
}: {
  name: Glyph;
  size?: number;
  color?: string;
}) {
  const theme = useTheme();
  const Glyph = Icons[name];
  return <Glyph size={size} color={color ?? theme.muted} />;
}
export function Tool({
  name,
  label,
  onPress,
  size = 16,
  disabled = false,
}: {
  name: Glyph;
  label: string;
  onPress: () => void;
  size?: number;
  disabled?: boolean;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      accessibilityLabel={label}
      disabled={disabled}
      hitSlop={3}
      onPress={onPress}
      className="w-9 h-10 items-center justify-center active:opacity-60"
    >
      <Icon name={name} size={size} />
    </Pressable>
  );
}
export function Row({
  label,
  name,
  onPress,
}: {
  label: string;
  name: Glyph;
  onPress: () => void;
}) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      onPress={onPress}
      className="flex-row items-center gap-3 px-2.5 min-h-11 rounded-lg active:opacity-60"
    >
      <Icon name={name} size={18} color={theme.bright} />
      <Text
        className="flex-1 font-medium text-sm"
        style={{ color: theme.bright }}
      >
        {label}
      </Text>
    </Pressable>
  );
}
export function Action({
  label,
  onPress,
  disabled = false,
}: {
  label: string;
  onPress: () => void;
  disabled?: boolean;
}) {
  const theme = useTheme();
  return (
    <Pressable
      accessibilityRole="button"
      disabled={disabled}
      onPress={onPress}
      className="min-h-11 px-4 rounded-full justify-center items-center"
      style={{ backgroundColor: theme.accent, opacity: disabled ? 0.5 : 1 }}
    >
      <Text className="font-semibold text-[13px] text-white">{label}</Text>
    </Pressable>
  );
}
export function Heading({ title, back }: { title: string; back: () => void }) {
  const theme = useTheme();
  return (
    <View
      className="flex-row items-center px-3 min-h-14 gap-2 border-b"
      style={{ borderColor: theme.line }}
    >
      <Tool name="ArrowLeft" label="Back to chat" onPress={back} />
      <Text
        className="font-semibold flex-1 text-sm"
        style={{ color: theme.bright }}
      >
        {title}
      </Text>
    </View>
  );
}
