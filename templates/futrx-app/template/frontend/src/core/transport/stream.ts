// Messages from the server for as long as a screen is open (server-sent events). The backend side is Routes.Stream.
import { type Connection, lost, pass, stayConnected } from "#core/transport/connection.ts";
import { ask, RequestError } from "#core/transport/request.ts";

export function openStream<T>(path: string, receive: (message: T) => void, show: (now: Connection) => void): () => void {
  return stayConnected(async ({ signal, opened, heard }) => {
    // Not EventSource: it hides why the server refused, and gives up after some errors.
    const { body } = await ask(path, { signal, cache: "no-store", headers: { Accept: "text/event-stream" } });
    if (!body) {
      throw lost();
    }
    opened();
    for await (const { event, data } of events(body)) {
      heard();
      if (event === "done") {
        return;
      }
      if (event === "problem") {
        const { message, code } = data as { message: string; code: string };
        throw new RequestError(message, code);
      }
      if (event === "message") {
        pass(receive, data as T);
      }
    }
    throw lost();
  }, show);
}

async function* events(body: ReadableStream<Uint8Array>): AsyncGenerator<{ event: string; data: unknown }> {
  const reader = body.getReader();
  const decoder = new TextDecoder();
  let text = "";
  try {
    for (let part = await reader.read(); !part.done; part = await reader.read()) {
      text += decoder.decode(part.value, { stream: true });
      const blocks = text.split("\n\n");
      text = blocks.pop() ?? "";
      for (const block of blocks) {
        const [, event = "", data = "null"] = block.match(/^event: (.*)\ndata: (.*)$/) ?? [];
        yield { event, data: JSON.parse(data) };
      }
    }
  } finally {
    reader.cancel().catch(() => {});
  }
}
