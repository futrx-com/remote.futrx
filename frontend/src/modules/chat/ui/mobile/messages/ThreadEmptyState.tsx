import { useState } from "react";
import {
  Animated,
  Platform,
  Text,
  View,
  useWindowDimensions,
  type TextStyle,
} from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useTurnEnter } from "@/modules/chat/hooks/useTurnEnter";

const serif = Platform.select({
  web: "ui-serif, Georgia, Cambria, 'Times New Roman', Times, serif",
  ios: "Georgia",
  default: "serif",
});

/**
 * `text-balance`: wrapped lines come out about as long as each other instead
 * of one full line and a short one. The text is measured once, then given the
 * narrowest width that keeps its line count.
 */
function BalancedText({
  children,
  style,
}: {
  children: string;
  style: TextStyle;
}) {
  const [fit, setFit] = useState<{ lines: number; width: number }>();
  return (
    <Text
      style={[style, fit && { maxWidth: fit.width }]}
      onTextLayout={(event) => {
        const lines = event.nativeEvent.lines;
        if (!fit) {
          if (lines.length < 2) return;
          const total = lines.reduce((sum, line) => sum + line.width, 0);
          setFit({
            lines: lines.length,
            width: Math.ceil(total / lines.length) + 8,
          });
        } else if (lines.length > fit.lines) {
          // Too tight for the word breaks: widen until the count holds.
          setFit({ ...fit, width: fit.width + 8 });
        }
      }}
    >
      {children}
    </Text>
  );
}

export function ThreadEmptyState() {
  const t = useTheme();
  const { width } = useWindowDimensions();
  const roomy = width >= 640;
  const enter = useTurnEnter();
  return (
    <Animated.View
      className="w-full items-center"
      style={[
        {
          maxWidth: 768,
          alignSelf: "center",
          paddingHorizontal: 20,
          paddingBottom: roomy ? 28 : 20,
        },
        enter,
      ]}
    >
      <Text
        accessibilityRole="header"
        style={{
          color: t.bright,
          fontFamily: serif,
          fontSize: roomy ? 42 : 32,
          lineHeight: roomy ? 52.5 : 40,
          letterSpacing: roomy ? -1.47 : -1.12,
          textAlign: "center",
        }}
      >
        What’s on your mind?
      </Text>
      <View style={{ marginTop: 8, maxWidth: 464, alignItems: "center" }}>
        <BalancedText
          key={width}
          style={{
            color: t.muted,
            fontFamily: "Geist_400Regular",
            fontSize: 14,
            lineHeight: 22.75,
            textAlign: "center",
          }}
        >
          Your work can keep running on your server after you close this tab.
        </BalancedText>
      </View>
    </Animated.View>
  );
}
