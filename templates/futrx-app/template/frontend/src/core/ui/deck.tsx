import { type ComponentType, useLayoutEffect, useRef, useState } from "react";
import { flushSync } from "react-dom";

import { ActiveScreen } from "#core/hooks/use-active-screen.ts";
import { back, go, tabPath, type Motion, type Route } from "#core/state/router.ts";
import { PullToRefresh } from "#core/ui/pull.tsx";
import { watchSwipe } from "#core/ui/swipe.ts";

type DeckProps = {
  route: Route;
  tabs: string[];
  Page: ComponentType<{ path: string }>;
  onRefresh: () => Promise<unknown>;
};

function pane(stage: HTMLElement, path: string) {
  return [...stage.querySelectorAll<HTMLElement>(".pane")].find((item) => item.dataset.path === path);
}

function canMove() {
  return document.visibilityState === "visible" && !matchMedia("(prefers-reduced-motion: reduce)").matches;
}

const position = (x: number) => `translate3d(${100 * x}%,0,0)`;

// Both live screens follow the finger. Finishing a drag animates only the
// remaining distance. Details travel above their parent at a different speed.
function slide(from: HTMLElement, to: HTMLElement | undefined, motion: Motion) {
  const push = motion === "push", pop = motion === "pop";
  const direction = motion === "next" || push ? -1 : 1;
  const front = push ? to : pop ? from : undefined;
  const layers = to ? [from, to] : [from];
  const animations: Animation[] = [];
  let progress = 0;
  let disposed = false;
  layers.forEach((element) => { element.dataset.moving = ""; });
  if (front) front.dataset.front = "";
  function move(fraction: number) {
    progress = fraction;
    from.style.transform = position((push ? -0.24 : direction) * fraction);
    if (to) to.style.transform = position((pop ? -0.24 : -direction) * (1 - fraction));
  }
  function clear() {
    disposed = true;
    animations.forEach((animation) => animation.cancel());
    for (const element of layers) {
      element.style.removeProperty("transform");
      delete element.dataset.moving;
      delete element.dataset.front;
    }
  }
  function finish(commit: boolean, done: () => void) {
    const end = commit ? 1 : 0;
    const distance = Math.abs(end - progress);
    const start = layers.map((element) => element.style.transform);
    move(end);
    if (!canMove() || !from.animate || distance < 0.005) {
      clear();
      done();
      return;
    }
    const duration = Math.round(115 + distance * (commit ? 165 : 95));
    for (const [i, element] of layers.entries()) {
      animations.push(element.animate(
        [{ transform: start[i]! }, { transform: element.style.transform }],
        { duration, easing: "cubic-bezier(.2,.8,.2,1)" }
      ));
    }
    Promise.allSettled(animations.map((animation) => animation.finished)).then(() => {
      if (disposed) return;
      clear();
      done();
    });
  }
  move(0);
  return { from, to, move, finish, clear, get settling() { return animations.length > 0; } };
}

export function Deck({ route, tabs, Page, onRefresh }: DeckProps) {
  const stage = useRef<HTMLDivElement>(null);
  const last = useRef(route);
  const sliding = useRef<ReturnType<typeof slide>>();
  const [mounted, mount] = useState([route.path]);
  const paths = [...new Set([...mounted, last.current.path, route.path])];

  useLayoutEffect(() => {
    const el = stage.current!;
    const previous = last.current;
    last.current = route;
    const current = pane(el, route.path)!;
    const outgoing = pane(el, previous.path);
    // Keep the new pane even if a second tap interrupts the transition.
    if (!mounted.includes(route.path)) mount((entries) => [...entries, route.path]);
    // Keep visited roots and the active stack, including scroll offsets and unsaved form state.
    function settle() {
      sliding.current = undefined;
      mount((entries) => {
        const roots = tabs.map(tabPath);
        const keep = entries.filter((path) => roots.includes(path) || route.parents.includes(path) || path === route.path);
        if (!keep.includes(route.path)) keep.push(route.path);
        return keep.length === entries.length && keep.every((path, i) => path === entries[i]) ? entries : keep;
      });
    }
    const drag = sliding.current;
    if (drag?.to === current && !drag.settling) {
      drag.finish(true, settle);
    } else {
      drag?.clear();
      if (outgoing && outgoing !== current && route.motion !== "none" && canMove()) {
        sliding.current = slide(outgoing, current, route.motion);
        sliding.current.finish(true, settle);
      } else {
        settle();
      }
    }

    return watchSwipe(el.parentElement!, route, tabs, {
      begin(path, motion) {
        sliding.current?.clear();
        sliding.current = undefined;
        if (!canMove()) return;
        if (path && !pane(el, path)) flushSync(() => mount((list) => [...list, path]));
        sliding.current = slide(current, path ? pane(el, path) : undefined, motion);
      },
      move: (fraction) => sliding.current?.move(fraction),
      end(path) {
        if (path) {
          if (route.root) go(path);
          else back(path);
        } else {
          sliding.current?.finish(false, settle);
        }
      }
    });
  }, [route, tabs]);

  useLayoutEffect(() => () => sliding.current?.clear(), []);
  return (
    <div className="stage" ref={stage}>
      <PullToRefresh onRefresh={onRefresh} />
      {paths.map((path) => {
        const active = path === route.path;
        return (
          <div className="pane" data-path={path} inert={!active} aria-hidden={active ? undefined : "true"} key={path}>
            <ActiveScreen.Provider value={active}>
              <Page path={path} />
            </ActiveScreen.Provider>
          </div>
        );
      })}
    </div>
  );
}
