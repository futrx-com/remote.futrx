import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useEffect, useRef } from "react";
import { Animated, Easing, View } from "react-native";

// A single placeholder bar. Callers size it with utility classes so the
// placeholder can trace the real layout instead of a generic grey box.
export function Skeleton({ className = "" }: { className?: string }) {
  const theme = useTheme();
  const pulse = useRef(new Animated.Value(0.55)).current;
  useEffect(() => {
    const loop = Animated.loop(
      Animated.sequence([
        Animated.timing(pulse, {
          toValue: 1,
          duration: 950,
          easing: Easing.inOut(Easing.ease),
          useNativeDriver: true,
        }),
        Animated.timing(pulse, {
          toValue: 0.55,
          duration: 950,
          easing: Easing.inOut(Easing.ease),
          useNativeDriver: true,
        }),
      ]),
    );
    loop.start();
    return () => loop.stop();
  }, [pulse]);
  return (
    <View
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
      className={`rounded-full overflow-hidden ${className}`}
    >
      <Animated.View
        style={{ flex: 1, opacity: pulse, backgroundColor: theme.tint }}
      />
    </View>
  );
}
