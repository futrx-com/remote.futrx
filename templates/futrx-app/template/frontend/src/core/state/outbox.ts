// Things added without a connection. They are kept on this device and sent as soon as the server answers.
// Phones do nothing for a closed app, so that is when the app is open again.
import { newId } from "#core/services/id.ts";
import { refresh } from "#core/state/data.ts";
import { RequestError, send } from "#core/transport/request.ts";

export interface Waiting {
  id: string;
  path: string;
  body: Record<string, unknown>;
  at: string;
  problem?: string; // Why the server refused it. The user decides what happens then.
}

const START = "outbox:";
const PATIENCE = 10_000; // A weak signal can take forever. Trying again is safe, because the id stays the same.
const AGAIN = 30_000;
const UNREACHABLE = ["offline", "signed_out", "unreachable"];
const LATER = ["failed", "unavailable"];
const listeners = new Set<() => void>();
let list: Waiting[] = readAll();
let sending = false;

function readAll(): Waiting[] {
  try {
    return Object.keys(localStorage)
      .filter((key) => key.startsWith(START))
      .map((key) => JSON.parse(localStorage.getItem(key) ?? "") as Waiting)
      .sort((a, b) => a.at.localeCompare(b.at));
  } catch {
    return [];
  }
}

function show() {
  list = readAll();
  listeners.forEach((listener) => listener());
}

function keep(item: Waiting) {
  try {
    localStorage.setItem(START + item.id, JSON.stringify(item));
  } catch {
    throw new Error("There is no connection, and this device has no room to keep it until there is.");
  }
  show();
}

export function discard(id: string) {
  localStorage.removeItem(START + id);
  show();
}

export const waiting = () => list;

export function subscribeOutbox(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

const deliver = ({ id, path, body }: Waiting) => send("POST", path, { ...body, id }, PATIENCE);
const cannotReach = (error: unknown) => error instanceof RequestError && UNREACHABLE.includes(error.code);

// Says whether it is on the server or waits here. Throws if the server refuses it, so the form can show why.
export async function addAnywhere(path: string, body: Record<string, unknown>): Promise<"saved" | "waiting"> {
  const item = { id: newId(), path, body, at: new Date().toISOString() };
  try {
    await deliver(item);
  } catch (error) {
    if (!cannotReach(error)) {
      throw error;
    }
    keep(item);
    return "waiting";
  }
  await refresh(path);
  return "saved";
}

export async function sendWaiting(): Promise<void> {
  const ready = list.filter(({ problem }) => !problem);
  if (sending || !ready.length) {
    return;
  }
  sending = true;
  const done = new Set<string>();
  for (const item of ready) {
    try {
      await deliver(item);
      discard(item.id);
      done.add(item.path);
    } catch (error) {
      if (cannotReach(error)) {
        break;
      }
      if (error instanceof RequestError && LATER.includes(error.code)) {
        continue; // The server has a problem of its own. This one stays for the next try.
      }
      keep({ ...item, problem: (error as Error).message });
    }
  }
  sending = false;
  if (done.size) {
    await refresh(...done);
  }
}

export function startOutbox() {
  const look = () => document.visibilityState === "visible" && sendWaiting();
  look();
  window.addEventListener("online", look);
  document.addEventListener("visibilitychange", look);
  setInterval(look, AGAIN);
}
