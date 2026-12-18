import { Platform } from "react-native";

// The browser preview uses a scoped cookie on the preview origin. The native
// HTTP and WebSocket clients share the device's cookie jar for this host.
export function endpoint(origin: string, path: string) {
  if (Platform.OS !== "web" || window.location.origin === origin)
    return origin + path;
  if (origin !== process.env.EXPO_PUBLIC_REMOTE_URL)
    throw Error(
      "This browser preview is configured for " +
        (process.env.EXPO_PUBLIC_REMOTE_URL || "a specific Remote server") +
        ".",
    );
  return window.location.origin + "/remote-api" + path;
}

export class RequestError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

export async function request<T>(
  origin: string,
  path: string,
  method = "GET",
  body?: unknown,
): Promise<T> {
  const response = await fetch(endpoint(origin, path), {
    method,
    credentials: "include",
    redirect: path === "/auth/logout" ? "follow" : "error",
    headers:
      body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: JSON.stringify(body),
  });
  const data = await response.json().catch(() => null);
  if (!response.ok)
    throw new RequestError(
      response.status,
      data?.error || "Remote request failed (" + response.status + ").",
    );
  return data;
}

export function subscribe<T>(
  origin: string,
  path: () => string,
  receive: (data: T) => void,
  connection?: (socket: WebSocket | null) => void,
) {
  let closed = false;
  let socket: WebSocket;
  let timer: ReturnType<typeof setTimeout>;
  let delay = 750;
  function open() {
    socket = new WebSocket(endpoint(origin, path()).replace(/^http/, "ws"));
    socket.onopen = () => {
      if (!closed) {
        delay = 750;
        connection?.(socket);
      }
    };
    socket.onmessage = (event) => {
      if (!closed) receive(JSON.parse(event.data));
    };
    socket.onerror = () => socket.close();
    socket.onclose = () => {
      if (closed) return;
      connection?.(null);
      timer = setTimeout(open, delay);
      delay = Math.min(15000, delay * 2);
    };
  }
  open();
  return () => {
    closed = true;
    clearTimeout(timer);
    socket.close();
  };
}
