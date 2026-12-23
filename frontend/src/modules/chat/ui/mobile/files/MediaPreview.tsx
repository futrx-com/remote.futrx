import { Image } from "react-native";
import { Play } from "@/core/ui/mobile/icons.tsx";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { openMediaViewer } from "@/modules/chat/hooks/useMediaViewer.ts";

export function MediaPreview({
  url,
  name,
  kind,
  alt,
  attachment = false,
}: {
  url: string;
  name: string;
  kind: "image" | "video";
  alt?: string;
  title?: string;
  attachment?: boolean;
}) {
  return (
    <Button
      label={`Open ${name} in viewer`}
      onClick={() => openMediaViewer({ url, name, kind })}
      className={`max-w-full overflow-hidden rounded-xl border border-line bg-surface ${attachment ? "h-20 w-20" : "my-2 self-start"}`}
    >
      <Div className="items-center justify-center overflow-hidden bg-black/10">
        {kind === "video" ? (
          <>
            <Div
              className={`w-full bg-black/30 ${attachment ? "h-20" : "h-44 w-72"}`}
            />
            <Div className="absolute h-9 w-9 items-center justify-center rounded-full border border-white/30 bg-black/65">
              <IcoOf as={Play} className="h-5 w-5 text-white" />
            </Div>
          </>
        ) : (
          <Image
            source={{ uri: url }}
            accessibilityLabel={alt || name}
            resizeMode={attachment ? "cover" : "contain"}
            style={
              attachment
                ? { width: 80, height: 80 }
                : { width: 288, height: 220, maxWidth: "100%" }
            }
          />
        )}
      </Div>
      {!attachment && kind === "video" && (
        <Span className="truncate px-3 py-2 text-left text-xs text-ink-100">
          {alt || name}
        </Span>
      )}
    </Button>
  );
}
