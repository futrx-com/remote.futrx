import { useRef, useState } from "react";
import {
  PanResponder,
  type GestureResponderEvent,
  type View,
} from "react-native";

const initialView = { x: 0, y: 0, scale: 1 };
const clampScale = (scale: number) => Math.min(8, Math.max(0.25, scale));

type Touch = { pageX: number; pageY: number };
function measure(touches: readonly Touch[]) {
  if (touches.length < 1) return null;
  const [first, second = first] = touches;
  return {
    x: (first.pageX + second.pageX) / 2,
    y: (first.pageY + second.pageY) / 2,
    distance: Math.hypot(
      first.pageX - second.pageX,
      first.pageY - second.pageY,
    ),
    fingers: Math.min(touches.length, 2),
  };
}

/**
 * Pan and zoom for a diagram or image, as on web: drag with one finger, pinch
 * with two, and the controls move the view in steps. An inline diagram leaves
 * one finger to the page so the chat still scrolls past it.
 */
export function useZoomViewport(diagram?: "inline" | "fullscreen") {
  const [view, setView] = useState(initialView);
  const surface = useRef<View>(null);
  const size = useRef({ width: 0, height: 0 });
  const origin = useRef({ x: 0, y: 0 });
  const last = useRef<ReturnType<typeof measure>>(null);
  const inline = diagram === "inline";

  function pan(dx: number, dy: number) {
    const { width, height } = size.current;
    const clamp = (value: number, limit: number) =>
      Math.max(-limit, Math.min(limit, value));
    setView((current) => ({
      ...current,
      x: clamp(current.x + dx, (width * current.scale) / 2),
      y: clamp(current.y + dy, (height * current.scale) / 2),
    }));
  }

  function zoom(factor: number, x = 0, y = 0, dx = 0, dy = 0) {
    setView((current) => {
      const scale = clampScale(current.scale * factor);
      const ratio = scale / current.scale;
      // Anchor the content at the moving touch midpoint.
      return {
        scale,
        x: x + dx + (current.x - x) * ratio,
        y: y + dy + (current.y - y) * ratio,
      };
    });
  }

  function reset() {
    setView(initialView);
  }

  function move(event: GestureResponderEvent) {
    const previous = last.current;
    const next = measure(event.nativeEvent.touches);
    last.current = next;
    if (!previous || !next || previous.fingers !== next.fingers) return;
    if (next.fingers === 1) {
      pan(next.x - previous.x, next.y - previous.y);
      return;
    }
    if (!previous.distance || !next.distance) return;
    zoom(
      next.distance / previous.distance,
      previous.x - origin.current.x - size.current.width / 2,
      previous.y - origin.current.y - size.current.height / 2,
      next.x - previous.x,
      next.y - previous.y,
    );
  }

  const responder = useRef(
    PanResponder.create({
      onStartShouldSetPanResponder: (event) =>
        !inline || event.nativeEvent.touches.length > 1,
      onMoveShouldSetPanResponder: (event) =>
        !inline || event.nativeEvent.touches.length > 1,
      onPanResponderTerminationRequest: () => inline,
      onPanResponderGrant: (event) => {
        last.current = measure(event.nativeEvent.touches);
        surface.current?.measure((_x, _y, _w, _h, pageX, pageY) => {
          origin.current = { x: pageX, y: pageY };
        });
      },
      onPanResponderMove: move,
      onPanResponderRelease: () => {
        last.current = null;
      },
      onPanResponderTerminate: () => {
        last.current = null;
      },
    }),
  ).current;

  return {
    view,
    surface,
    handlers: responder.panHandlers,
    onLayout: (width: number, height: number) => {
      size.current = { width, height };
    },
    pan,
    zoom,
    reset,
  };
}
