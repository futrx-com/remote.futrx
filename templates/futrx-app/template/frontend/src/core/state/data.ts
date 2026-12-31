// What the screens know from the server. Every screen that shows the same address shares one copy, so a change appears everywhere.
import { read, RequestError } from "#core/transport/request.ts";

export interface Data<T> {
  value: T | undefined;
  error: RequestError | null;
  savedAt: string | null;
}

interface Entry {
  now: Data<unknown>;
  busy: Promise<void> | null;
  again: boolean;
  listeners: Set<() => void>;
}

const entries = new Map<string, Entry>();
const EMPTY: Data<unknown> = { value: undefined, error: null, savedAt: null };

function entry(path: string): Entry {
  let found = entries.get(path);
  if (!found) {
    found = { now: EMPTY, busy: null, again: false, listeners: new Set() };
    entries.set(path, found);
  }
  return found;
}

function show(item: Entry, now: Data<unknown>) {
  item.now = now;
  item.listeners.forEach((listener) => listener());
}

function load(path: string): Promise<void> {
  const item = entry(path);
  if (item.busy) {
    item.again = true; // It may have started before the change, so its answer can be old.
    return item.busy;
  }
  item.busy = (async () => {
    do {
      item.again = false;
      try {
        const { data, savedAt } = await read(path);
        show(item, { value: data, error: null, savedAt });
      } catch (error) {
        show(item, { ...item.now, error: error instanceof RequestError ? error : new RequestError("Something went wrong.", "failed") });
      }
    } while (item.again);
    item.busy = null;
  })();
  return item.busy;
}

export function subscribe(path: string, listener: () => void): () => void {
  const item = entry(path);
  item.listeners.add(listener);
  load(path);
  return () => item.listeners.delete(listener);
}

export const current = (path: string) => entry(path).now;

// Loads again everything on screen whose address starts with one of these. Call it after a change.
export async function refresh(...starts: string[]): Promise<void> {
  const open = [...entries].filter(([path, item]) => item.listeners.size && (!starts.length || starts.some((start) => path.startsWith(start))));
  await Promise.all(open.map(([path]) => load(path)));
}

// Shows a change before the server has answered.
export function patch<T>(path: string, change: (value: T) => T) {
  const item = entry(path);
  if (item.now.value !== undefined) {
    show(item, { ...item.now, value: change(item.now.value as T) });
  }
}

export function keepFresh() {
  const again = () => document.visibilityState === "visible" && refresh();
  document.addEventListener("visibilitychange", again);
  window.addEventListener("online", again);
}
