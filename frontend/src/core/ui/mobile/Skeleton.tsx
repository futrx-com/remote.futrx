import { useEffect, useRef } from "react";
import { Animated, Easing } from "react-native";

// A single placeholder bar. Callers size it with utility classes so the
// placeholder can trace the real layout instead of a generic grey box.
export function Skeleton({ className = "" }: { className?: string }) {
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
    <Animated.View
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
      className={`rounded-full bg-tint-strong ${className}`}
      style={{ opacity: pulse }}
    />
  );
}
