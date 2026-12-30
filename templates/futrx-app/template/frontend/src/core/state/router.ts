// Tabs share one history entry. Only opening a detail adds a step to Back.
import { flushSync } from "react-dom";

export type Motion = "next" | "previous" | "push" | "pop" | "none";
export interface Route {
  path: string;
  parents: string[];
  tab: string;
  root: boolean;
  motion: Motion;
}

const listeners = new Set<() => void>();
let current: Route;
let tabs: string[] = [];
const sections = new Map<string, string>();
export const tabPath = (tab: string) => sections.get(tab) ?? tab;
let pending: URL | undefined;
const clean = (path: string) => path.replace(/(.)\/$/, "$1");
const here = () => clean(window.location.pathname);
export const route = () => current;

export function subscribeRoute(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

function rootTab(path: string) {
  return tabs.find((tab) => tab === path || (sections.has(tab) && path.startsWith(tab + "/")));
}

function snapshot(parents: string[], motion: Motion): Route {
  const path = here();
  const base = parents[0] ?? path;
  const tab = rootTab(base) ?? tabs.find((t) => base.startsWith(t + "/")) ?? "/";
  if (sections.has(tab) && rootTab(base)) sections.set(tab, base);
  return { path, tab, parents, motion, root: Boolean(rootTab(path)) };
}

function show(parents: string[], motion: Motion) {
  current = snapshot(parents, motion);
  flushSync(() => listeners.forEach((listener) => listener()));
}

function tabMotion(tab: string): Motion {
  const distance = tabs.indexOf(tab) - tabs.indexOf(current.tab);
  if (!distance) return current.root ? "none" : "pop";
  return distance > 0 ? "next" : "previous";
}

function select(url: URL, tab: string) {
  const motion = tabMotion(tab);
  if (current.parents.length) {
    // Unwind the detail stack before replacing its root, including on a rapid second tap.
    const unwinding = Boolean(pending);
    pending = url;
    if (!unwinding) window.history.go(-current.parents.length);
    return;
  }
  window.history.replaceState({ parents: [] }, "", url);
  show([], motion);
}

export function go(path: string, { replace = false } = {}) {
  const url = new URL(path, window.location.origin);
  if (url.origin !== window.location.origin) throw new Error("Only screens of this app can be opened this way.");
  const target = clean(url.pathname);
  const tab = rootTab(target);
  if (tab && !replace && current.root && current.tab === tab && target === tab && !url.search) {
    const scroller = document.getElementById("content");
    scroller?.scrollTo({ top: 0, behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "instant" : "smooth" });
    return;
  }
  if (tab && !replace && target === tab && !url.search) url.pathname = tabPath(tab);
  if (url.pathname + url.search === window.location.pathname + window.location.search) return;
  if (tab) {
    select(url, tab);
    return;
  }
  if (pending) return;
  if (current.parents.at(-1) === target && !url.search) {
    window.history.back();
    return;
  }
  const parents = replace ? current.parents : [...current.parents, current.path];
  window.history[replace ? "replaceState" : "pushState"]({ parents }, "", url);
  show(parents, replace ? "none" : "push");
}

export function back(fallback: string) {
  if (pending) return;
  if (current.parents.length) {
    window.history.back();
  } else {
    // A deep link has no in-app predecessor. Never send its Back button outside the app.
    window.history.replaceState({ parents: [] }, "", fallback);
    show([], "pop");
  }
}

// A section such as Chat can change its selected conversation while staying at tab level.
export function startRouter(paths: string[], tabSections: string[] = []) {
  tabs = paths;
  sections.clear();
  for (const tab of tabSections) sections.set(tab, tab);
  current = snapshot(window.history.state?.parents ?? [], "none");
  window.addEventListener("popstate", (event) => {
    const parents: string[] = event.state?.parents ?? [];
    const destination = pending;
    pending = undefined;
    if (destination) {
      window.history.replaceState({ parents: [] }, "", destination);
      show([], tabMotion(rootTab(clean(destination.pathname))!));
      return;
    }
    const native = (event as PopStateEvent & { hasUAVisualTransition?: boolean }).hasUAVisualTransition;
    const motion = parents.length < current.parents.length ? "pop" : "push";
    show(parents, native ? "none" : motion);
  });
  navigator.serviceWorker?.addEventListener("message", ({ data }) => typeof data?.open === "string" && data.open.startsWith("/") && go(data.open));
}

// Compares an address with a pattern such as /notes/:id. Returns what was in the open places, or null.
export function match(pattern: string, path: string): Record<string, string> | null {
  const wanted = pattern.split("/");
  const parts = path.replace(/(.)\/$/, "$1").split("/");
  if (wanted.length !== parts.length) {
    return null;
  }
  const found: Record<string, string> = {};
  for (const [at, part] of wanted.entries()) {
    const value = parts[at] ?? "";
    if (part.startsWith(":")) {
      found[part.slice(1)] = decodeURIComponent(value);
    } else if (part !== value) {
      return null;
    }
  }
  return found;
}
