import { useEffect } from "react";
import { Platform, ScrollView } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type { Glyph } from "@/core/ui/mobile/Controls";
import { useSurfaceShortcuts } from "@/modules/chat/hooks/useSurfaceShortcuts";
import type { SurfaceOption } from "@/modules/chat/models/surface";

export type SurfaceLauncherItem = SurfaceOption & { icon: Glyph };

export function SurfaceLauncher({
  surfaces,
  onOpen,
  onClose,
}: {
  surfaces: SurfaceLauncherItem[];
  onOpen: (id: string) => void;
  onClose: () => void;
}) {
  const { surfaceShortcutService } = useSurfaceShortcuts();
  const keys = surfaceShortcutService.assign(surfaces);
  useEffect(() => {
    if (Platform.OS !== "web") return;
    function handleKey(event: KeyboardEvent) {
      if (event.key === "Escape") {
        event.preventDefault();
        onClose();
        return;
      }
      if (
        event.isComposing ||
        event.repeat ||
        event.ctrlKey ||
        event.metaKey ||
        event.altKey ||
        (event.target instanceof HTMLElement &&
          (event.target.matches("input,textarea,select") ||
            event.target.isContentEditable))
      )
        return;
      const match = surfaces.find(
        ({ id }) => keys.get(id) === event.key.toUpperCase(),
      );
      if (!match) return;
      event.preventDefault();
      onOpen(match.id);
    }
    window.addEventListener("keydown", handleKey);
    return () => window.removeEventListener("keydown", handleKey);
  }, [surfaces, keys, onClose, onOpen]);
  return (
    <Div className="flex-1" accessibilityViewIsModal>
      <Div className="flex min-h-[52px] justify-end items-center px-3">
        <Button
          onClick={onClose}
          label="Close surfaces"
          className="grid h-11 w-11 md:h-8 md:w-8 place-items-center rounded-lg text-ink-400"
        >
          <Ico name="X" className="h-4 w-4" />
        </Button>
      </Div>
      <ScrollView
        className="flex-1"
        contentContainerStyle={{
          flexGrow: 1,
          justifyContent: "center",
          paddingHorizontal: 32,
          paddingBottom: 64,
        }}
      >
        <Span
          className="mb-3 text-center text-[15px] font-semibold tracking-[-0.01em] text-ink-50"
          accessibilityRole="header"
        >
          Open a surface
        </Span>
        <Div className="gap-1">
          {surfaces.map(({ id, icon, label }) => (
            <Button
              key={id}
              onClick={() => onOpen(id)}
              label={label}
              className="flex h-11 w-full items-center gap-3.5 rounded-xl px-3 text-[14px] text-ink-100 hover:bg-tint-strong"
            >
              <Ico name={icon} className="h-[18px] w-[18px] text-ink-200" />
              <Span className="min-w-0 flex-1 truncate">{label}</Span>
              {keys.has(id) && (
                <Div className="grid h-6 w-6 place-items-center rounded-md bg-tint text-xs text-ink-400">
                  {keys.get(id)}
                </Div>
              )}
            </Button>
          ))}
        </Div>
      </ScrollView>
    </Div>
  );
}
