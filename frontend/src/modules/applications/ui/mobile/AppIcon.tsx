import { Image, View } from "react-native";
import { SvgXml } from "react-native-svg";
import { API_ROUTES } from "@/core/constants/routes";
import { useAppArtwork } from "@/modules/applications/hooks/useAppArtwork";
import { useTheme } from "@/core/ui/mobile/Controls";
import type { AppApplication } from "@/modules/applications/models/application.ts";
import { Ico } from "@/core/ui/mobile/Ico";

type IconName = Parameters<typeof Ico>[0]["name"];

const BUILT_IN: Record<string, IconName> = {
  activity: "Activity",
  archive: "Archive",
  bell: "Bell",
  bot: "Bot",
  box: "Boxes",
  cache: "MemoryStick",
  clock: "Clock",
  code: "Code",
  cpu: "Cpu",
  database: "HardDrive",
  disk: "HardDrive",
  folder: "Folder",
  key: "Key",
  layers: "Boxes",
  memory: "MemoryStick",
  monitor: "Monitor",
  network: "Network",
  server: "Server",
  settings: "Settings",
  shield: "ShieldCheck",
  terminal: "Terminal",
  browser: "Globe",
  globe: "Globe",
  users: "Users",
};

const defaults: Record<string, IconName> = {
  "project-browser": "Globe",
  "file-manager": "Folder",
  terminal: "TerminalIcon",
  "scratch-tab": "Code",
  "code-editor": "Code",
};

function Artwork({ path, className }: { path: string; className: string }) {
  const theme = useTheme();
  const { artwork: image, clear } = useAppArtwork(path);
  const fallback = <Ico name="Server" className={className} />;
  if (!image) return fallback;
  if ("uri" in image)
    return (
      <Image
        source={image}
        resizeMode="contain"
        className={className}
        onError={clear}
      />
    );
  return (
    <View className={className}>
      <SvgXml
        width="100%"
        height="100%"
        color={theme.muted}
        xml={image.xml}
        fallback={fallback}
      />
    </View>
  );
}

export function AppIcon({
  application,
  className = "w-4 h-4",
}: {
  application: Pick<AppApplication, "id" | "icon" | "name">;
  className?: string;
}) {
  const icon = application.icon?.trim() ?? "";
  if (icon.startsWith("ui/")) {
    const path = API_ROUTES.applications.uiAsset(application.id, icon.slice(3));
    return <Artwork key={path} path={path} className={className} />;
  }
  return (
    <Ico
      name={
        BUILT_IN[icon.toLowerCase()] ?? defaults[application.id] ?? "Server"
      }
      className={className}
    />
  );
}
