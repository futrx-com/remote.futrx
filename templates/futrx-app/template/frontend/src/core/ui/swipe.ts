import { axis, completes, destination } from "#core/services/swipe.ts";
import { tabPath, type Motion, type Route } from "#core/state/router.ts";

type Gesture = {
  x: number;
  y: number;
  width: number;
  sign: number;
  sample: number;
  at: number;
  last: number;
  speed: number;
  target?: string;
};

type Controls = {
  begin: (to: string | undefined, motion: Motion) => void;
  move: (fraction: number) => void;
  end: (to?: string) => void;
};

function ownsDrag(target: Element, stage: HTMLElement) {
  if (target.closest("dialog, input, textarea, select, [contenteditable], [role=slider], .trend, .segmented, canvas, video, .bottom, [data-no-swipe]")) return true;
  for (let el: Element | null = target; el && el !== stage; el = el.parentElement) {
    if (el.scrollWidth > el.clientWidth + 1 && /auto|scroll/.test(getComputedStyle(el).overflowX)) return true;
  }
  return false;
}

// The dock accepts the same gestures as the page on tab screens.
export function watchSwipe(stage: HTMLElement, route: Route, tabs: string[], controls: Controls) {
  let drag: Gesture | undefined;
  let parent: string | undefined;
  const cancel = () => {
    if (drag?.sign) controls.end();
    drag = undefined;
  };

  function start(event: TouchEvent) {
    cancel();
    const finger = event.touches[0];
    if (!finger || event.touches.length !== 1 || !matchMedia("(width < 44rem)").matches) return;
    if (route.root && tabs.length < 2) return;
    if (document.querySelector("dialog[open]") || (window.visualViewport && window.visualViewport.scale > 1)) return;
    const target = event.target as Element;
    if (!target.closest(".stage") && !(route.root && target.closest(".nav"))) return;
    const x = finger.clientX, width = stage.clientWidth;
    if (!route.root) parent = route.parents.at(-1) ?? document.getElementById("content")?.dataset.back;
    // Leave the outermost strip to the system Back and Forward gestures.
    if (x < 18 || x > width - 18 || (!route.root && (!parent || x > 72))) return;
    if (ownsDrag(target, stage) || window.getSelection()?.isCollapsed === false) return;
    drag = { x, y: finger.clientY, width, sign: 0, at: event.timeStamp, sample: x, last: event.timeStamp, speed: 0 };
  }

  function move(event: TouchEvent) {
    const finger = event.touches[0];
    if (!drag) return;
    if (!finger || event.touches.length !== 1 || !event.cancelable || event.defaultPrevented) return cancel();
    const dx = finger.clientX - drag.x;
    if (!drag.sign) {
      const direction = axis(dx, finger.clientY - drag.y);
      if (direction === "waiting") return;
      if (direction !== "horizontal" || (!route.root && dx < 0) || window.getSelection()?.isCollapsed === false) return cancel();
      drag.sign = Math.sign(dx);
      const tab = route.root && destination(tabs, route.tab, dx);
      drag.target = tab ? tabPath(tab) : parent;
      controls.begin(drag.target, route.root ? (dx < 0 ? "next" : "previous") : "pop");
    }
    event.preventDefault();
    const elapsed = event.timeStamp - drag.at;
    if (elapsed > 0) drag.speed = drag.sign * (finger.clientX - drag.sample) / elapsed;
    if (elapsed >= 65) {
      drag.sample = finger.clientX;
      drag.at = event.timeStamp;
    }
    drag.last = event.timeStamp;
    const fraction = Math.max(0, dx * drag.sign / drag.width);
    controls.move(drag.target ? Math.min(fraction, 1) : 0.09 * (1 - Math.exp(-fraction * 3)));
  }

  function end(event: TouchEvent) {
    const saved = drag;
    drag = undefined;
    if (!saved?.sign) return;
    // Releasing a swipe over a button or link must not activate it.
    if (event.cancelable) event.preventDefault();
    const x = event.changedTouches[0]?.clientX ?? saved.x;
    const speed = event.timeStamp - saved.last > 90 ? 0 : saved.speed;
    const commit = completes((x - saved.x) * saved.sign, saved.width, speed);
    controls.end(commit ? saved.target : undefined);
  }

  stage.addEventListener("touchstart", start, { passive: true });
  stage.addEventListener("touchmove", move, { passive: false });
  stage.addEventListener("touchend", end, { passive: false });
  stage.addEventListener("touchcancel", cancel);
  window.addEventListener("resize", cancel);
  document.addEventListener("visibilitychange", cancel);
  return () => {
    stage.removeEventListener("touchstart", start);
    stage.removeEventListener("touchmove", move);
    stage.removeEventListener("touchend", end);
    stage.removeEventListener("touchcancel", cancel);
    window.removeEventListener("resize", cancel);
    document.removeEventListener("visibilitychange", cancel);
  };
}
