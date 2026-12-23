import { useEffect, useRef } from "react";
import { Animated, Easing, Platform } from "react-native";
import { useReducedMotion } from "@/modules/chat/hooks/useReducedMotion";

/** The web `.turn-enter` animation: a 320ms fade that settles 4px upward. */
export function useTurnEnter() {
  const reduced = useReducedMotion();
  const value = useRef(new Animated.Value(reduced ? 1 : 0)).current;
  useEffect(() => {
    if (reduced) {
      value.setValue(1);
      return;
    }
    const animation = Animated.timing(value, {
      toValue: 1,
      duration: 320,
      easing: Easing.bezier(0.2, 0.9, 0.3, 1),
      useNativeDriver: Platform.OS !== "web",
      isInteraction: false,
    });
    animation.start();
    return () => animation.stop();
  }, [reduced, value]);
  return {
    opacity: value,
    transform: [
      {
        translateY: value.interpolate({
          inputRange: [0, 1],
          outputRange: [4, 0],
        }),
      },
    ],
  };
}
