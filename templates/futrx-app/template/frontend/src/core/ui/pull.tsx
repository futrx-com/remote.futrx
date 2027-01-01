import { useEffect, useRef, useState } from "react";

import { Spinner } from "#core/ui/button.tsx";
import { icons } from "#core/ui/icons.ts";

const TRIGGER = 64;
const FARTHEST = 92;
const HIDDEN = -64;
const SEEN_MS = 600; // Stays up long enough to be seen.

// Pull down from the top of any screen to refresh. Installed apps have no browser version of this.
export function PullToRefresh({ onRefresh }: { onRefresh: () => Promise<unknown> }) {
  const [distance, setDistance] = useState(0);
  const [busy, setBusy] = useState(false);
  const mark = useRef<HTMLDivElement>(null);
  const latest = useRef({ onRefresh, busy });
  latest.current = { onRefresh, busy };

  useEffect(() => {
    const stage = mark.current?.parentElement;
    if (!stage) {
      return;
    }
    let start: { x: number; y: number; pulling: boolean } | null = null;
    let pulled = 0;
    const show = (next: number) => {
      pulled = next;
      setDistance(next);
    };

    function onStart(event: TouchEvent) {
      start = null;
      const touch = event.touches[0];
      const target = event.target as Element;
      if (!touch || event.touches.length !== 1 || latest.current.busy || target.closest("dialog, nav, textarea, input[type=range]")) {
        return;
      }
      for (let item: Element | null = target; item && item !== stage; item = item.parentElement) {
        if (item.scrollTop > 0) {
          return;
        }
      }
      if (target.closest(".scroll")) {
        start = { x: touch.clientX, y: touch.clientY, pulling: false };
      }
    }

    function onMove(event: TouchEvent) {
      const touch = event.touches[0];
      if (!start || !touch) {
        return;
      }
      const down = touch.clientY - start.y;
      if (!start.pulling) {
        // The first movement decides: anything but down is a normal scroll or swipe.
        if (event.touches.length > 1 || down < 0 || Math.abs(touch.clientX - start.x) > down || !event.cancelable) {
          start = null;
          return;
        }
        start.pulling = down > 0;
      }
      event.preventDefault();
      show(Math.min(FARTHEST, Math.max(0, down) * 0.5));
    }

    async function onEnd(event: TouchEvent) {
      const release = start?.pulling && event.type === "touchend" && pulled >= TRIGGER;
      start = null;
      show(0);
      if (release) {
        setBusy(true);
        await Promise.allSettled([latest.current.onRefresh(), new Promise((done) => setTimeout(done, SEEN_MS))]);
        setBusy(false);
      }
    }

    stage.addEventListener("touchstart", onStart, { passive: true });
    stage.addEventListener("touchmove", onMove, { passive: false });
    stage.addEventListener("touchend", onEnd);
    stage.addEventListener("touchcancel", onEnd);
    return () => {
      stage.removeEventListener("touchstart", onStart);
      stage.removeEventListener("touchmove", onMove);
      stage.removeEventListener("touchend", onEnd);
      stage.removeEventListener("touchcancel", onEnd);
    };
  }, []);

  const ready = distance >= TRIGGER;
  const at = busy ? 14 : HIDDEN + distance * 1.3;
  return (
    <div className={`pull ${distance ? "held" : ""} ${ready ? "ready" : ""}`} ref={mark} role="status" style={{ transform: `translate(-50%, ${at}px)` }}>
      {busy ? (
        <>
          <Spinner size={20} />
          <span className="unseen">Refreshing</span>
        </>
      ) : distance ? (
        <>
          <icons.ArrowDown size={18} aria-hidden />
          {ready ? "Let go to refresh" : "Pull to refresh"}
        </>
      ) : null}
    </div>
  );
}
