import { View } from "react-native";
import { Tool, useTheme } from "@/core/ui/mobile/Controls";
import { Skeleton } from "@/core/ui/mobile/Skeleton";
import { ComposerSkeleton } from "./composer/ComposerSkeleton";
import { MessageSkeleton } from "./messages/MessageSkeleton";

export function ChatSkeleton({ onMenu }: { onMenu?: () => void }) {
  const theme = useTheme();
  return (
    <View className="flex-1" style={{ backgroundColor: theme.canvas }}>
      <View className="flex-row items-center gap-2 min-h-[52px] px-4 pb-2">
        {onMenu ? (
          <Tool name="Menu" label="Open chats" onPress={onMenu} />
        ) : (
          <View className="w-8 md:hidden" />
        )}
        <Skeleton className="hidden sm:flex h-2.5 w-14" />
        <Skeleton className="h-2.5 w-28 max-w-[45%]" />
        <Skeleton className="hidden md:flex ml-auto h-3 w-24" />
      </View>
      <View className="flex-1 overflow-hidden">
        <MessageSkeleton />
      </View>
      <ComposerSkeleton />
    </View>
  );
}
