import { useCallback, useEffect, useRef, useState } from "react";

import { refresh } from "#core/state/data.ts";
import { type Connection, CONNECTING } from "#core/transport/connection.ts";
import { openSocket, type Socket } from "#core/transport/socket.ts";
import { openStream } from "#core/transport/stream.ts";

// Shows the state. What happened while it was not connected is not sent again, so the screen loads its data anew.
function useConnection(): [Connection, (now: Connection) => void] {
  const [now, setNow] = useState(CONNECTING);
  const show = useCallback((next: Connection) => {
    setNow(next);
    if (next.state === "open") {
      refresh();
    }
  }, []);
  return [now, show];
}

// useStream("/api/notes/events", () => refresh("/api/notes")); With null it doesn't connect.
export function useStream<T>(path: string | null, receive: (message: T) => void): Connection {
  const [now, show] = useConnection();
  const latest = useRef(receive);
  latest.current = receive;
  useEffect(() => {
    if (path) {
      show(CONNECTING);
      return openStream<T>(path, (message) => latest.current(message), show);
    }
  }, [path, show]);
  return now;
}

// const { state, send } = useSocket<Said, Say>(`/api/rooms/${id}/socket`, (said) => add(said)); With null it doesn't connect.
export function useSocket<In, Out>(path: string | null, receive: (message: In) => void): Connection & Pick<Socket<Out>, "send"> {
  const [now, show] = useConnection();
  const latest = useRef(receive);
  const socket = useRef<Socket<Out> | null>(null);
  latest.current = receive;
  useEffect(() => {
    if (path) {
      show(CONNECTING);
      const opened = openSocket<In, Out>(path, (message) => latest.current(message), show);
      socket.current = opened;
      return () => {
        socket.current = null;
        opened.close();
      };
    }
  }, [path, show]);
  const send = useCallback<Socket<Out>["send"]>((message) => socket.current?.send(message) ?? false, []);
  return { ...now, send };
}
