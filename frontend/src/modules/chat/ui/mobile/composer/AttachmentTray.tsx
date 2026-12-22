import { View } from "react-native";
import { AttachmentChip } from "@/modules/chat/ui/mobile/composer/AttachmentChip";

export function AttachmentTray({
  paths,
  chatId,
  onRemove,
}: {
  paths: string[];
  chatId?: string;
  onRemove: (index: number) => void;
}) {
  if (!paths.length) return null;
  return (
    <View className="flex-row flex-wrap gap-1.5 pb-1.5">
      {paths.map((path, index) => (
        <AttachmentChip
          key={path + index}
          path={path}
          chatId={chatId}
          onRemove={() => onRemove(index)}
        />
      ))}
    </View>
  );
}
