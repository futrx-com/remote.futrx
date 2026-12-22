import { Pressable, Text, View } from "react-native";
import { X } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import type { QueuedPrompt } from "@/modules/chat/models/chat";

export function QueuedPromptList({
  queuedPrompts,
  onRemove,
}: {
  queuedPrompts: QueuedPrompt[];
  onRemove: (id: string) => void;
}) {
  const t = useTheme();
  if (!queuedPrompts.length) return null;
  return (
    <View className="gap-1 pb-1.5">
      {queuedPrompts.map((prompt) => (
        <View
          key={prompt.id}
          className="flex-row items-center gap-2 rounded-lg px-2.5"
          style={{ backgroundColor: t.tint }}
        >
          <Text
            numberOfLines={2}
            className="flex-1 py-1.5"
            style={{ color: t.muted, fontSize: 12.5 }}
          >
            Queued · {prompt.text}
          </Text>
          <Pressable
            accessibilityRole="button"
            accessibilityLabel="Remove queued prompt"
            hitSlop={4}
            onPress={() => onRemove(prompt.id)}
            className="w-8 h-8 items-center justify-center active:opacity-60"
          >
            <X size={14} color={t.muted} />
          </Pressable>
        </View>
      ))}
    </View>
  );
}
