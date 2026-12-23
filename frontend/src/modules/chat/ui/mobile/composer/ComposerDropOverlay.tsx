import { Text, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

export function ComposerDropOverlay() {
  const t = useTheme();
  return (
    <View
      pointerEvents="none"
      className="absolute inset-0 z-10 items-center justify-center rounded-[22px] border border-dashed"
      style={{ borderColor: t.accentBorder, backgroundColor: t.accentRing }}
    >
      <Text className="font-medium" style={{ color: t.link, fontSize: 13 }}>
        Drop files to attach
      </Text>
    </View>
  );
}
