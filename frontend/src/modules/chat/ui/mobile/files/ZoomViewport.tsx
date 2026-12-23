import { type ReactNode } from "react";
import { Pressable, View } from "react-native";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { useZoomViewport } from "@/modules/chat/hooks/useZoomViewport.mobile.ts";
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  ChevronUp,
  Minus,
  Plus,
  RotateCcw,
} from "@/core/ui/mobile/icons.tsx";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { IcoOf } from "@/core/ui/mobile/Ico";

export function ZoomViewport({
  children,
  diagram,
}: {
  children: ReactNode;
  diagram?: "inline" | "fullscreen";
}) {
  const { view, surface, handlers, onLayout, pan, zoom, reset } =
    useZoomViewport(diagram);
  const t = useTheme();

  function control(
    label: string,
    icon: ReactNode,
    action: () => void,
    disabled = false,
  ) {
    return (
      <Pressable
        accessibilityRole="button"
        accessibilityLabel={label}
        accessibilityState={{ disabled }}
        disabled={disabled}
        onPress={action}
        style={({ pressed }) => ({
          width: 36,
          height: 36,
          alignItems: "center",
          justifyContent: "center",
          borderRadius: 6,
          borderWidth: 1,
          borderColor: t.line,
          backgroundColor: pressed ? t.tintActive : t.surface,
          opacity: disabled ? 0.5 : 1,
          transform: [{ scale: pressed ? 0.965 : 1 }],
        })}
      >
        {icon}
      </Pressable>
    );
  }
  return (
    <Div className="relative min-h-0 w-full flex-1">
      <View
        ref={surface}
        {...handlers}
        onLayout={(event) =>
          onLayout(
            event.nativeEvent.layout.width,
            event.nativeEvent.layout.height,
          )
        }
        style={[
          { flex: 1, minHeight: 0, overflow: "hidden" },
          { touchAction: diagram === "inline" ? "pan-y" : "none" } as object,
        ]}
      >
        <Div
          pointerEvents="none"
          className="h-full w-full items-center justify-center"
          style={{
            transform: [
              { translateX: view.x },
              { translateY: view.y },
              { scale: view.scale },
            ],
          }}
        >
          {children}
        </Div>
      </View>
      {diagram && (
        // A 3 x 3 grid pinned bottom-right over the drawing, as on web.
        <View
          pointerEvents="box-none"
          style={{
            position: "absolute",
            right: 4,
            bottom: 4,
            width: 3 * 36 + 2 * 4,
            flexDirection: "row",
            flexWrap: "wrap",
            gap: 4,
          }}
        >
          <View style={{ width: 36, height: 36 }} />
          {control(
            "Pan up",
            <IcoOf as={ChevronUp} className="h-4 w-4 text-ink-100" />,
            () => pan(0, 48),
          )}
          {control(
            "Zoom in",
            <IcoOf as={Plus} className="h-4 w-4 text-ink-100" />,
            () => zoom(1.25),
            view.scale >= 8,
          )}
          {control(
            "Pan left",
            <IcoOf as={ChevronLeft} className="h-4 w-4 text-ink-100" />,
            () => pan(48, 0),
          )}
          {control(
            "Reset view",
            <IcoOf as={RotateCcw} className="h-4 w-4 text-ink-100" />,
            reset,
          )}
          {control(
            "Pan right",
            <IcoOf as={ChevronRight} className="h-4 w-4 text-ink-100" />,
            () => pan(-48, 0),
          )}
          <View style={{ width: 36, height: 36 }} />
          {control(
            "Pan down",
            <IcoOf as={ChevronDown} className="h-4 w-4 text-ink-100" />,
            () => pan(0, -48),
          )}
          {control(
            "Zoom out",
            <IcoOf as={Minus} className="h-4 w-4 text-ink-100" />,
            () => zoom(0.8),
            view.scale <= 0.25,
          )}
        </View>
      )}
    </Div>
  );
}
