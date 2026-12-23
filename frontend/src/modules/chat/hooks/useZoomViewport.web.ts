import type {
  MouseEvent as ReactMouseEvent,
  PointerEvent as ReactPointerEvent,
} from "react";
import { useLayoutEffect, useRef, useState } from "react";

const initialView = { x: 0, y: 0, scale: 1 };

function clampScale(scale: number) {
  return Math.min(8, Math.max(0.25, scale));
}

function measureTouches(touches: TouchList) {
  if (touches.length !== 1 && touches.length !== 2) return null;
  const [first, second = first] = touches;
  return {
    x: (first.clientX + second.clientX) / 2,
    y: (first.clientY + second.clientY) / 2,
    distance: Math.hypot(
      first.clientX - second.clientX,
      first.clientY - second.clientY,
    ),
  };
}

export function useZoomViewport(diagram?: "inline" | "fullscreen") {
  const [view, setView] = useState(initialView);
  const drag = useRef<{ id: number; x: number; y: number } | null>(null);
  const gesture = useRef<ReturnType<typeof measureTouches>>(null);
  const startedOnContent = useRef(false);
  const surface = useRef<HTMLDivElement>(null);

  function pan(dx: number, dy: number) {
    const node = surface.current;
    if (!node) return;
    const clamp = (value: number, limit: number) =>
      Math.max(-limit, Math.min(limit, value));
    setView((current) => ({
      ...current,
      x: clamp(current.x + dx, (node.clientWidth * current.scale) / 2),
      y: clamp(current.y + dy, (node.clientHeight * current.scale) / 2),
    }));
  }

  function zoom(factor: number, x = 0, y = 0, dx = 0, dy = 0) {
    setView((current) => {
      const scale = clampScale(current.scale * factor);
      const ratio = scale / current.scale;
      // Anchor the content at the pointer or moving touch midpoint.
      return {
        scale,
        x: x + dx + (current.x - x) * ratio,
        y: y + dy + (current.y - y) * ratio,
      };
    });
  }

  useLayoutEffect(() => {
    const node = surface.current;
    if (!diagram || !node) return;
    let safariScale: number | null = null;

    function zoomAtPointer(event: MouseEvent, factor: number) {
      const rect = node!.getBoundingClientRect();
      if (!Number.isFinite(event.clientX) || !Number.isFinite(event.clientY)) {
        zoom(factor);
        return;
      }
      zoom(
        factor,
        event.clientX - rect.left - rect.width / 2,
        event.clientY - rect.top - rect.height / 2,
      );
    }

    function onWheel(event: WheelEvent) {
      if (!event.ctrlKey) return;
      event.preventDefault();
      if (safariScale !== null || gesture.current) return;
      zoomAtPointer(event, Math.exp(-event.deltaY / 100));
    }

    // Safari reports cumulative scale from the start of the pinch.
    function onGesture(event: Event) {
      event.preventDefault();
      if (event.type === "gestureend") {
        safariScale = null;
        return;
      }
      const pinch = event as MouseEvent & { scale: number };
      if (event.type === "gesturestart") {
        safariScale = 1;
        return;
      }
      if (!Number.isFinite(pinch.scale) || pinch.scale <= 0) return;
      const factor = pinch.scale / (safariScale ?? 1);
      safariScale = pinch.scale;
      // Touchscreen Safari also sends touch events with both finger positions.
      if (!gesture.current) zoomAtPointer(pinch, factor);
    }

    // These are bound natively because React's touchmove listener is passive,
    // which would ignore the preventDefault that stops the page from zooming.
    function trackTouches(event: TouchEvent) {
      gesture.current = measureTouches(event.targetTouches);
    }

    function moveTouches(event: TouchEvent) {
      const previous = gesture.current;
      const next = measureTouches(event.targetTouches);
      gesture.current = next;
      if (!previous || !next) return;
      if (event.targetTouches.length === 1) {
        if (diagram === "fullscreen")
          pan(next.x - previous.x, next.y - previous.y);
        return;
      }

      if (event.cancelable) event.preventDefault();
      if (!previous.distance || !next.distance) return;
      const rect = node!.getBoundingClientRect();
      const centerX = rect.left + rect.width / 2;
      const centerY = rect.top + rect.height / 2;
      zoom(
        next.distance / previous.distance,
        previous.x - centerX,
        previous.y - centerY,
        next.x - previous.x,
        next.y - previous.y,
      );
    }

    const events = ["gesturestart", "gesturechange", "gestureend"];
    node.addEventListener("wheel", onWheel, { passive: false });
    node.addEventListener("touchmove", moveTouches, { passive: false });
    const touchEvents = ["touchstart", "touchend", "touchcancel"] as const;
    for (const type of touchEvents)
      node.addEventListener(type, trackTouches, { passive: true });
    for (const type of events)
      node.addEventListener(type, onGesture, { passive: false });
    return () => {
      node.removeEventListener("wheel", onWheel);
      node.removeEventListener("touchmove", moveTouches);
      for (const type of touchEvents)
        node.removeEventListener(type, trackTouches);
      for (const type of events) node.removeEventListener(type, onGesture);
    };
  }, [diagram]);

  function reset() {
    setView(initialView);
  }

  function setScale(scale: number) {
    setView({ ...initialView, scale });
  }

  const surfaceEvents = {
    onPointerDown(event: ReactPointerEvent<HTMLDivElement>) {
      if (diagram && event.pointerType === "touch") return;
      if (event.button !== 0 || !event.isPrimary) return;
      startedOnContent.current = false;
      if (!diagram) {
        const rect = event.currentTarget
          .querySelector("img")
          ?.getBoundingClientRect();
        if (
          !rect ||
          event.clientX < rect.left ||
          event.clientX > rect.right ||
          event.clientY < rect.top ||
          event.clientY > rect.bottom
        )
          return;
      }
      startedOnContent.current = true;
      event.currentTarget.setPointerCapture(event.pointerId);
      drag.current = {
        id: event.pointerId,
        x: event.clientX,
        y: event.clientY,
      };
    },
    onPointerMove(event: ReactPointerEvent<HTMLDivElement>) {
      const pointer = drag.current;
      if (!pointer || pointer.id !== event.pointerId) return;
      pan(event.clientX - pointer.x, event.clientY - pointer.y);
      pointer.x = event.clientX;
      pointer.y = event.clientY;
    },
    onLostPointerCapture() {
      drag.current = null;
    },
    onClick(event: ReactMouseEvent) {
      if (diagram || startedOnContent.current) event.stopPropagation();
    },
    onDoubleClick() {
      if (view.scale === 1) zoom(2);
      else reset();
    },
  };

  return { view, surface, surfaceEvents, pan, zoom, reset, setScale };
}
