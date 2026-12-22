import { createElement } from "react";
import { Image, Linking, Modal, Platform, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";
import { VideoView, useVideoPlayer } from "expo-video";
import { useAudioPlayer, useAudioPlayerStatus } from "expo-audio";
import { WebView } from "react-native-webview";
import { ZoomViewport } from "@/modules/chat/ui/mobile/files/ZoomViewport.tsx";
import type { MediaViewerItem } from "@/core/models/workspaceFiles.ts";
import { useMediaViewer } from "@/modules/chat/hooks/useMediaViewer.ts";
import { Download, ExternalLink, X } from "@/core/ui/mobile/icons.tsx";
import { SafeArea } from "@/core/ui/mobile/SafeArea.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";

const ROUND =
  "h-9 w-9 items-center justify-center rounded-full bg-neutral-800/95 text-white";

// Full-screen host for the in-app media viewer. Mounted once per chat view;
// renders whatever mediaViewerStore currently holds.
export function MediaViewerOverlay() {
  const theme = useTheme();
  const { item, close } = useMediaViewer();

  if (!item) return null;

  return (
    <Modal
      transparent
      animationType="fade"
      onRequestClose={close}
      statusBarTranslucent
    >
      <View
        style={[
          { flex: 1, backgroundColor: "rgba(0,0,0,0.88)" },
          themeVars[theme === palette.dark ? "dark" : "light"],
        ]}
      >
        <SafeArea>
          <Div className="flex-none flex-row items-center justify-end gap-1.5 p-3">
            <Button
              onClick={() => void Linking.openURL(item.url).catch(() => {})}
              className={ROUND}
              label="Open media in new tab"
            >
              <IcoOf as={ExternalLink} className="h-4 w-4" />
            </Button>
            <Button
              onClick={() => void Linking.openURL(item.url).catch(() => {})}
              className={ROUND}
              label={`Download ${item.name}`}
            >
              <IcoOf as={Download} className="h-4 w-4" />
            </Button>
            <Button
              onClick={close}
              className={ROUND}
              label="Close media viewer"
            >
              <IcoOf as={X} className="h-4 w-4" />
            </Button>
          </Div>

          <View
            style={{
              flex: 1,
              minHeight: 0,
              alignItems: "center",
              justifyContent: "center",
              paddingHorizontal: 12,
              paddingBottom: 24,
            }}
          >
            <MediaContent item={item} />
          </View>
        </SafeArea>
      </View>
    </Modal>
  );
}

function MediaContent({ item }: { item: MediaViewerItem }) {
  switch (item.kind) {
    case "image":
      return (
        <ZoomViewport key={item.url}>
          <Image
            source={{ uri: item.url }}
            accessibilityLabel={item.name}
            resizeMode="contain"
            style={{ width: "100%", height: "100%", borderRadius: 16 }}
          />
        </ZoomViewport>
      );
    case "video":
      return <VideoContent url={item.url} />;
    case "audio":
      return <AudioContent item={item} />;
    case "pdf":
      return (
        <Div className="h-full min-h-0 w-full max-w-[920px] overflow-hidden rounded-md bg-white">
          {Platform.OS === "web" ? (
            createElement("iframe", {
              src: item.url,
              title: item.name,
              style: { width: "100%", height: "100%", border: 0 },
            })
          ) : (
            <WebView source={{ uri: item.url }} />
          )}
        </Div>
      );
  }
}

function VideoContent({ url }: { url: string }) {
  const player = useVideoPlayer(url, (video) => {
    video.play();
  });
  return (
    <VideoView
      player={player}
      nativeControls
      contentFit="contain"
      style={{
        width: "100%",
        height: "100%",
        borderRadius: 16,
        backgroundColor: "#000",
      }}
    />
  );
}

function AudioContent({ item }: { item: MediaViewerItem }) {
  const player = useAudioPlayer(item.url);
  const status = useAudioPlayerStatus(player);
  return (
    <Div className="w-[440px] max-w-[86%] rounded-lg border border-line bg-surface p-4">
      <Span className="mb-3 truncate text-[13px] text-ink-100">
        {item.name}
      </Span>
      <Button
        onClick={() => (status.playing ? player.pause() : player.play())}
        className="h-9 items-center justify-center rounded-md bg-accent-blue px-3 text-[13px] font-medium text-on-accent"
      >
        {status.playing ? "Pause" : "Play"}
      </Button>
    </Div>
  );
}
