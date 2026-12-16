import {
  useEffect,
  useRef,
  useState,
  useContext,
  type PropsWithChildren,
} from "react";
import {
  Animated,
  AccessibilityInfo,
  Easing,
  Platform,
  Pressable,
  Text,
  View,
} from "react-native";
import { Icon, useTheme } from "@/core/ui/mobile/Controls";
import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation";
import { useTurnInsights } from "@/modules/chat/hooks/useTurnInsights";
import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage";

import { reducedMotion } from "@/modules/chat/state/memory/mobile/reducedMotionContext";
export function MotionPreference({ children }: PropsWithChildren) {
  const [reduced, set] = useState(true);
  useEffect(() => {
    if (Platform.OS === "web") {
      const media = window.matchMedia("(prefers-reduced-motion: reduce)");
      const sync = () => set(media.matches);
      sync();
      media.addEventListener("change", sync);
      return () => media.removeEventListener("change", sync);
    }
    let live = true;
    const sub = AccessibilityInfo.addEventListener("reduceMotionChanged", set);
    void AccessibilityInfo.isReduceMotionEnabled().then((v) => {
      if (live) set(v);
    });
    return () => {
      live = false;
      sub.remove();
    };
  }, []);
  return (
    <reducedMotion.Provider value={reduced}>{children}</reducedMotion.Provider>
  );
}
// Samples of --ease-spring in src/styles/theme.css.
const curve = [
  0, 0.054, 0.177, 0.33, 0.482, 0.62, 0.732, 0.818, 0.88, 0.923, 0.952, 0.971,
  0.983, 0.99, 0.995, 0.997, 1,
];
function spring(t: number) {
  const x = t * (curve.length - 1),
    i = Math.floor(x);
  return curve[i] + ((curve[i + 1] ?? 1) - curve[i]) * (x - i);
}
const useNativeDriver = Platform.OS !== "web";
function useTransition(target: number, duration: number, initial: number) {
  const reduced = useContext(reducedMotion);
  const value = useRef(new Animated.Value(initial)).current;
  useEffect(() => {
    if (reduced) {
      value.setValue(target);
      return;
    }
    const animation = Animated.timing(value, {
      toValue: target,
      duration,
      easing: spring,
      useNativeDriver,
      isInteraction: false,
    });
    animation.start();
    return () => animation.stop();
  }, [target, reduced, duration, value]);
  return value;
}
export function TurnEnter({
  children,
  step = false,
}: PropsWithChildren<{ step?: boolean }>) {
  const value = useTransition(1, 320, 0);
  return (
    <Animated.View
      style={{
        paddingLeft: step ? 36 : 0,
        minHeight: step ? 28 : 0,
        opacity: value,
        transform: [
          {
            translateY: value.interpolate({
              inputRange: [0, 1],
              outputRange: [4, 0],
            }),
          },
        ],
      }}
    >
      {children}
    </Animated.View>
  );
}
export function RunChevron({ open }: { open: boolean }) {
  const value = useTransition(+open, 280, +open);
  return (
    <Animated.View
      style={{
        transform: [
          {
            rotate: value.interpolate({
              inputRange: [0, 1],
              outputRange: ["0deg", "180deg"],
            }),
          },
        ],
      }}
    >
      <Icon name="ChevronDown" size={14} />
    </Animated.View>
  );
}
function Spinner() {
  const t = useTheme();
  const reduced = useContext(reducedMotion);
  const value = useRef(new Animated.Value(0)).current;
  useEffect(() => {
    if (reduced) return;
    const animation = Animated.loop(
      Animated.timing(value, {
        duration: 1000,
        toValue: 1,
        easing: Easing.linear,
        useNativeDriver,
        isInteraction: false,
      }),
    );
    animation.start();
    return () => animation.stop();
  }, [reduced, value]);
  return (
    <Animated.View
      style={{
        transform: [
          {
            rotate: value.interpolate({
              inputRange: [0, 1],
              outputRange: ["0deg", "360deg"],
            }),
          },
        ],
      }}
    >
      <Icon name="Loader" color={t.accent} size={16} />
    </Animated.View>
  );
}
export function LiveRun({
  startedAt,
  parts = [],
  open = false,
  toggle,
}: {
  startedAt?: number;
  parts?: AssistantMessagePart[];
  open?: boolean;
  toggle?: () => void;
}) {
  const t = useTheme();
  const [now, tick] = useState(Date.now);
  const mounted = useRef(now);
  useEffect(() => {
    const timer = setInterval(() => tick(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  const { turnInsightService } = useTurnInsights();
  const { turnPresentationService } = useTurnPresentation();
  const activity = turnInsightService.activity(parts);
  const steps = parts.filter(
    (p) => p.kind === "tool" || p.kind === "collaboration",
  ).length;
  return (
    <TurnEnter>
      <Pressable
        disabled={!toggle}
        accessibilityRole={toggle ? "button" : undefined}
        accessibilityState={toggle ? { expanded: open } : undefined}
        onPress={toggle}
        className="flex-row items-center gap-2 self-start"
        style={{ minHeight: toggle ? 44 : 28, maxWidth: "100%" }}
      >
        {activity.waiting ? (
          <Icon name="MessageSquare" color={t.warning} size={16} />
        ) : (
          <Spinner />
        )}
        <View
          className="flex-row flex-wrap items-baseline gap-x-2"
          style={{ flexShrink: 1, minWidth: 0 }}
        >
          <Text
            accessibilityLiveRegion="polite"
            className="font-medium text-[13px] leading-5"
            style={{ color: t.text, flexShrink: 1 }}
          >
            {activity.label}
          </Text>
          <Text
            className="font-sans text-xs"
            style={{ color: t.muted, fontVariant: ["tabular-nums"] }}
          >
            {turnPresentationService.duration(
              now - (startedAt || mounted.current),
            )}
            {steps ? " · " + steps + (steps === 1 ? " step" : " steps") : ""}
          </Text>
        </View>
        {toggle && <RunChevron open={open} />}
      </Pressable>
    </TurnEnter>
  );
}
