import { Pressable, View } from "react-native";
import { ArrowUp, Clock } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";

/**
 * While the agent works the primary button is Stop, as on web. Typing a
 * follow-up brings the queue button back beside it.
 */
export function SendControls({
  running,
  hasContent,
  disabled,
  onSend,
  onStop,
}: {
  running: boolean;
  hasContent: boolean;
  disabled: boolean;
  onSend: () => void;
  onStop: () => void;
}) {
  const t = useTheme();
  const showSubmit = !running || hasContent;
  return (
    <View className="flex-row items-center gap-1.5">
      {running && (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Stop"
          onPress={onStop}
          className="w-9 h-9 items-center justify-center rounded-full active:opacity-80"
          style={{ backgroundColor: t.bright }}
        >
          <View
            style={{
              width: 11,
              height: 11,
              borderRadius: 2,
              backgroundColor: t.canvas,
            }}
          />
        </Pressable>
      )}
      {showSubmit && (
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={running ? "Queue message" : "Send message"}
          accessibilityState={{ disabled }}
          disabled={disabled}
          className="w-9 h-9 items-center justify-center rounded-full"
          style={{ backgroundColor: t.accent, opacity: disabled ? 0.48 : 1 }}
          onPress={onSend}
        >
          {running ? (
            <Clock size={16} color={t.onAccent} />
          ) : (
            <ArrowUp size={18} color={t.onAccent} />
          )}
        </Pressable>
      )}
    </View>
  );
}
