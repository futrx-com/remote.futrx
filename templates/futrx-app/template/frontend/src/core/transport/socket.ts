// Messages in both directions while a screen is open (WebSocket). The backend side is Routes.Socket.
import { type Connection, lost, pass, stayConnected } from "#core/transport/connection.ts";
import { RequestError } from "#core/transport/request.ts";

export interface Socket<Out> {
  send: (message: Out | ArrayBuffer | Blob) => boolean; // False when it is not connected. Nothing is kept for later.
  close: () => void;
}

const BEAT = "beat";
const FINISHED = 1000;
const REFUSED = 4000;

export function openSocket<In, Out>(path: string, receive: (message: In) => void, show: (now: Connection) => void): Socket<Out> {
  const address = new URL(path, location.href);
  address.protocol = address.protocol === "https:" ? "wss:" : "ws:";
  let open: WebSocket | null = null;

  const close = stayConnected(
    ({ signal, opened, heard }) =>
      new Promise((resolve, reject) => {
        const socket = new WebSocket(address);
        socket.binaryType = "arraybuffer";
        socket.onopen = () => {
          open = socket;
          opened();
        };
        socket.onmessage = ({ data }) => {
          heard();
          if (data === BEAT) {
            socket.send(BEAT);
          } else if (!signal.aborted) {
            pass(receive, typeof data === "string" ? JSON.parse(data) : data);
          }
        };
        const end = (code: number, reason: string) => {
          open = open === socket ? null : open;
          if (code === FINISHED) {
            resolve();
          } else {
            reject(code >= REFUSED ? new RequestError(reason, "refused") : lost());
          }
        };
        socket.onclose = ({ code, reason }) => end(code, reason);
        signal.addEventListener("abort", () => {
          socket.close();
          end(0, ""); // A dead connection can take minutes to close.
        });
      }),
    show
  );

  return {
    close,
    send: (message) => {
      if (open?.readyState !== WebSocket.OPEN) {
        return false;
      }
      open.send(message instanceof ArrayBuffer || message instanceof Blob ? message : JSON.stringify(message));
      return true;
    }
  };
}
