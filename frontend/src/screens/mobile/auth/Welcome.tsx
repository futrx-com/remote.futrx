import { palette } from "../../../../mobile/theme";
import { useEffect, useState } from "react";
import {
  AccessibilityInfo,
  Animated,
  Easing,
  Platform,
  Image,
  Pressable,
  ScrollView,
  StatusBar,
  StyleSheet,
  Text,
  View,
  useWindowDimensions,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";

const theme = palette.dark;

const accent = theme.accent;
const slides = [
  {
    title: "Welcome to\nRemote",
    body: "Give each coding project its own Linux workspace on your server.",
  },
  {
    title: "Keep working\nfrom anywhere",
    body: "Your AI agents keep running when you close your laptop. Review their changes from any browser.",
  },
  {
    title: "Connect to\nyour server",
    body: "Use the address where you open Remote in your browser, or ask the person who invited you for the URL.",
  },
];

export function Welcome({ onFinish }: { onFinish: () => void }) {
  const [step, setStep] = useState(0);
  const { width, height } = useWindowDimensions();
  const [position] = useState(() => new Animated.Value(0));
  const [reduceMotion, setReduceMotion] = useState(false);
  const [pageWidth, setPageWidth] = useState(0);

  useEffect(() => {
    void AccessibilityInfo.isReduceMotionEnabled().then(setReduceMotion);
    const subscription = AccessibilityInfo.addEventListener(
      "reduceMotionChanged",
      setReduceMotion,
    );
    return () => subscription.remove();
  }, []);

  useEffect(() => {
    if (reduceMotion) {
      position.setValue(step);
      return;
    }
    const transition = Animated.timing(position, {
      toValue: step,
      duration: 320,
      easing: Easing.out(Easing.cubic),
      useNativeDriver: Platform.OS !== "web",
    });
    transition.start();
    return () => transition.stop();
  }, [step, position, reduceMotion]);

  const translateX = position.interpolate({
    inputRange: [0, 1],
    outputRange: [0, -pageWidth],
  });
  const last = step === slides.length - 1;
  const logoSize = Math.min(154, width * 0.36, Math.max(96, height * 0.18));

  return (
    <SafeAreaView style={styles.shell}>
      <StatusBar barStyle="light-content" />
      <ScrollView contentContainerStyle={styles.center}>
        <View style={styles.content}>
          <View
            accessible
            accessibilityRole="progressbar"
            accessibilityLabel="Introduction"
            accessibilityValue={{ min: 1, now: step + 1, max: slides.length }}
            style={styles.progress}
          >
            {slides.map(({ title }, index) => (
              <View
                key={title}
                style={[styles.track, index <= step && styles.current]}
              />
            ))}
          </View>
          <View
            style={styles.viewport}
            onLayout={(event) => setPageWidth(event.nativeEvent.layout.width)}
          >
            <Animated.View
              style={[styles.pages, { transform: [{ translateX }] }]}
            >
              {slides.map((slide, index) => (
                <View
                  key={slide.title}
                  style={styles.page}
                  aria-hidden={index !== step}
                >
                  <View style={styles.art}>
                    <Image
                      source={require("../../../../public/brand-mark.png")}
                      accessibilityLabel="Remote"
                      resizeMode="contain"
                      style={{ width: logoSize, height: logoSize }}
                    />
                  </View>
                  <View style={styles.space} />
                  <View accessibilityLiveRegion="polite" style={styles.copy}>
                    <Text
                      accessibilityRole="header"
                      style={[
                        styles.heading,
                        { fontSize: Math.min(52, width * 0.117) },
                      ]}
                    >
                      {slide.title}
                    </Text>
                    <Text style={styles.body}>{slide.body}</Text>
                  </View>
                </View>
              ))}
            </Animated.View>
          </View>
          <View style={styles.actions}>
            <Pressable
              accessibilityRole="button"
              onPress={step === 0 ? onFinish : () => setStep(step - 1)}
              style={({ pressed }) => [
                styles.secondary,
                pressed && styles.pressed,
              ]}
            >
              <Text style={styles.label}>{step === 0 ? "Skip" : "Back"}</Text>
            </Pressable>
            <Pressable
              accessibilityRole="button"
              onPress={last ? onFinish : () => setStep(step + 1)}
              style={({ pressed }) => [
                styles.primary,
                pressed && styles.pressed,
              ]}
            >
              <Text style={styles.label}>Continue</Text>
            </Pressable>
          </View>
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  shell: { flex: 1, backgroundColor: theme.app },
  center: { flexGrow: 1, alignItems: "center" },
  content: {
    flexGrow: 1,
    width: "100%",
    maxWidth: 480,
    paddingHorizontal: 20,
    paddingTop: 16,
    paddingBottom: 24,
  },
  progress: { flexDirection: "row", gap: 7 },
  track: { flex: 1, height: 4, borderRadius: 2, backgroundColor: theme.raised },
  current: { backgroundColor: accent },
  viewport: { flexGrow: 1, overflow: "hidden" },
  pages: { flexGrow: 1, flexDirection: "row" },
  page: { width: "100%", flexShrink: 0 },
  art: {
    alignItems: "center",
    justifyContent: "center",
    flexGrow: 2,
    paddingTop: 32,
  },
  space: { flexGrow: 2, minHeight: 48 },
  copy: { gap: 14, paddingHorizontal: 5 },
  heading: { fontWeight: "700", letterSpacing: -1.3, color: theme.bright },
  body: { fontSize: 18, lineHeight: 26, color: theme.muted },
  actions: {
    flexDirection: "row",
    alignItems: "center",
    gap: 12,
    marginTop: 22,
  },
  primary: {
    flex: 1,
    alignItems: "center",
    justifyContent: "center",
    minHeight: 44,
    backgroundColor: accent,
    borderRadius: 8,
  },
  secondary: {
    width: "25%",
    minHeight: 44,
    alignItems: "center",
    justifyContent: "center",
  },
  pressed: { opacity: 0.65 },
  label: { fontSize: 14, fontWeight: "500", color: theme.onAccent },
});
