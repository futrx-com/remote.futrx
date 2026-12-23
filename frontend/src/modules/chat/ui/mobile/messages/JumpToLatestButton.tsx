import { useEffect, useRef } from "react";
import { Animated, Easing, Platform } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { ArrowDown } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div } from "@/core/ui/mobile/Dom";
import { useReducedMotion } from "@/modules/chat/hooks/useReducedMotion";

const useNativeDriver = Platform.OS !== "web";

/** One dot of the working indicator: it lifts and brightens in turn. */
function Dot({ index, animate }: { index: number; animate: boolean }) {
  const t = useTheme();
  const value = useRef(new Animated.Value(0)).current;
  useEffect(() => {
    if (!animate) return;
    const loop = Animated.loop(
      Animated.sequence([
        Animated.delay(index * 120),
        Animated.timing(value, {
          toValue: 1,
          duration: 240,
          easing: Easing.out(Easing.quad),
          useNativeDriver,
          isInteraction: false,
        }),
        Animated.timing(value, {
          toValue: 0,
          duration: 240,
          easing: Easing.in(Easing.quad),
          useNativeDriver,
          isInteraction: false,
        }),
        Animated.delay(720 - index * 120),
      ]),
    );
    loop.start();
    return () => loop.stop();
  }, [animate, index, value]);
  return (
    <Animated.View
      style={{
        width: 4,
        height: 4,
        borderRadius: 2,
        backgroundColor: t.bright,
        opacity: value.interpolate({
          inputRange: [0, 1],
          outputRange: [0.65, 1],
        }),
        transform: [
          {
            translateY: value.interpolate({
              inputRange: [0, 1],
              outputRange: [0, -3],
            }),
          },
        ],
      }}
    />
  );
}

export function JumpToLatestButton({
  running,
  onClick,
}: {
  running: boolean;
  onClick: () => void;
}) {
  const reduced = useReducedMotion();
  const enter = useRef(new Animated.Value(reduced ? 1 : 0)).current;
  useEffect(() => {
    if (reduced) return;
    Animated.timing(enter, {
      toValue: 1,
      duration: 160,
      easing: Easing.out(Easing.cubic),
      useNativeDriver,
      isInteraction: false,
    }).start();
  }, [reduced, enter]);
  return (
    <Div
      pointerEvents="box-none"
      className="absolute bottom-3 left-0 right-0 z-10 items-center"
    >
      <Animated.View
        style={{
          opacity: enter,
          transform: [
            {
              scale: enter.interpolate({
                inputRange: [0, 1],
                outputRange: [0.9, 1],
              }),
            },
          ],
        }}
      >
        <Button
          onClick={onClick}
          className={`inline-flex h-8 items-center justify-center rounded-full border border-line-strong bg-surface text-ink-50 shadow-sm ${running ? "w-10 gap-1" : "w-8"}`}
          label="Scroll to end"
        >
          {running ? (
            [0, 1, 2].map((index) => (
              <Dot key={index} index={index} animate={!reduced} />
            ))
          ) : (
            <IcoOf as={ArrowDown} className="size-5" />
          )}
        </Button>
      </Animated.View>
    </Div>
  );
}
