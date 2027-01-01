// Keeps a stream or socket connected while the app is on screen. Phones cut connections of apps in the background anyway.
import { RequestError } from "#core/transport/request.ts";

export interface Connection {
  state: "connecting" | "open" | "closed"; // Closed means finished or refused. It doesn't try again.
  problem: RequestError | null;
}

export interface Line {
  signal: AbortSignal;
  opened: () => void;
  heard: () => void;
}

export const CONNECTING: Connection = { state: "connecting", problem: null };
const SILENCE = 60_000; // The server says something every 25 seconds.
const LONGEST = 30_000;
const TRY_AGAIN = ["offline", "signed_out", "unreachable", "unavailable", "failed"];

export const lost = () => new RequestError("The connection was lost. Trying again.", "offline");

// connect resolves when it is finished for good, and throws when it is cut off or refused.
export function stayConnected(connect: (line: Line) => Promise<void>, show: (now: Connection) => void): () => void {
  let current: AbortController | null = null;
  let timer: ReturnType<typeof setTimeout> | undefined;
  let tries = 0;
  let over = false;

  async function start() {
    clearTimeout(timer);
    if (over || current || document.visibilityState === "hidden") {
      return;
    }
    const mine = new AbortController();
    current = mine;
    let silence: ReturnType<typeof setTimeout> | undefined;
    const heard = () => {
      clearTimeout(silence);
      silence = setTimeout(() => mine.abort(), SILENCE);
    };
    const opened = () => {
      if (current === mine) {
        tries = 0;
        show({ state: "open", problem: null });
      }
    };
    heard();
    let problem: RequestError | null = null;
    try {
      await connect({ signal: mine.signal, opened, heard });
    } catch (error) {
      problem = error instanceof RequestError ? error : lost();
    }
    clearTimeout(silence);
    if (current !== mine) {
      return;
    }
    current = null;
    if (problem && TRY_AGAIN.includes(problem.code)) {
      show({ state: "connecting", problem });
      timer = setTimeout(start, Math.min(LONGEST, 1000 * 2 ** tries) * (0.75 + Math.random() / 2)); // Not all devices at the same moment.
      tries += 1;
    } else {
      stop();
      show({ state: "closed", problem });
    }
  }

  function pause() {
    clearTimeout(timer);
    const open = current;
    current = null;
    open?.abort();
  }

  function look() {
    if (document.visibilityState === "hidden") {
      pause();
      show(CONNECTING);
    } else {
      tries = 0;
      start();
    }
  }

  function stop() {
    over = true;
    pause();
    document.removeEventListener("visibilitychange", look);
    window.removeEventListener("online", look);
  }

  document.addEventListener("visibilitychange", look);
  window.addEventListener("online", look);
  start();
  return stop;
}

// A mistake in a screen must not cut the connection.
export function pass<T>(receive: (message: T) => void, message: T) {
  try {
    receive(message);
  } catch (error) {
    reportError(error);
  }
}
