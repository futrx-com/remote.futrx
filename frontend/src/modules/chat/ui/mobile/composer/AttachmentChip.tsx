import { Image, Pressable, Text, View } from "react-native";
import { File as FileIcon, X } from "@/core/ui/mobile/icons";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useFile } from "@/core/hooks/useFile";
import { API_ROUTES } from "@/core/constants/routes";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile";

/** An attached file: a thumbnail for an image, a name chip for anything else. */
export function AttachmentChip({
  path,
  chatId,
  onRemove,
}: {
  path: string;
  chatId?: string;
  onRemove: () => void;
}) {
  const t = useTheme();
  const { fileService } = useFile();
  const { origin, endpoint } = useMobileRemote();
  const name = path.split("/").pop() || path;
  if (chatId && fileService.viewableMediaKind(name) === "image") {
    return (
      <View
        className="relative w-20 h-20 rounded-lg overflow-hidden border"
        style={{ borderColor: t.line, backgroundColor: t.surface }}
      >
        <Image
          source={{
            uri: endpoint(origin(), API_ROUTES.chats.mediaOpen(chatId, path)),
          }}
          accessibilityLabel={name}
          resizeMode="cover"
          style={{ width: "100%", height: "100%" }}
        />
        <Pressable
          accessibilityRole="button"
          accessibilityLabel={`Remove ${name}`}
          hitSlop={6}
          onPress={onRemove}
          className="absolute top-1 right-1 w-6 h-6 rounded-md items-center justify-center active:opacity-70"
          style={{ backgroundColor: "rgba(0,0,0,0.7)" }}
        >
          <X size={12} color="#fff" />
        </Pressable>
      </View>
    );
  }
  return (
    <View
      className="flex-row items-center max-w-full gap-1.5 rounded-md border pl-2 min-h-10"
      style={{ borderColor: t.line, backgroundColor: t.surface }}
    >
      <FileIcon size={14} color={t.link} />
      <Text
        numberOfLines={1}
        className="shrink"
        style={{ color: t.text, fontSize: 12, maxWidth: 180 }}
      >
        {name}
      </Text>
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={`Remove ${name}`}
        hitSlop={4}
        onPress={onRemove}
        className="w-8 h-8 items-center justify-center active:opacity-60"
      >
        <X size={14} color={t.muted} />
      </Pressable>
    </View>
  );
}
