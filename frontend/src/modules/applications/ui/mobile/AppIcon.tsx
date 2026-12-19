// The mark shown for a catalog application. Built-in keys map to the same
// glyphs as the web build. An application that ships its own `ui/` artwork
// falls back to the Server mark on native: the asset route needs the browser's
// session cookie, which a native image request does not carry.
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
  users: "Users",
};

export function AppIcon({
  application,
  className = "w-4 h-4",
}: {
  application: Pick<AppApplication, "id" | "icon" | "name">;
  className?: string;
}) {
  const icon = application.icon?.trim() ?? "";
  return (
    <Ico
      name={BUILT_IN[icon.toLowerCase()] ?? "Server"}
      className={className}
    />
  );
}
