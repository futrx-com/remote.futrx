import { endpoint } from "@/core/transport/http/remoteConnection.mobile";

function encode(value: string) {
  const bytes = new TextEncoder().encode(value);
  return btoa(String.fromCharCode(...bytes));
}

export async function uploadChatFile(
  origin: string,
  chatId: string,
  name: string,
  mimeType: string,
  bytes: Uint8Array,
) {
  const root = endpoint(origin, "/api/uploads");
  const init = await fetch(root, {
    method: "POST",
    credentials: "include",
    headers: {
      "Tus-Resumable": "1.0.0",
      "Upload-Length": String(bytes.length),
      "Upload-Metadata":
        "chatId " +
        encode(chatId) +
        ",filename " +
        encode(name) +
        ",filetype " +
        encode(mimeType || "application/octet-stream"),
    },
  });
  const location = init.headers.get("location");
  if (!init.ok || !location) throw Error("Could not start upload.");
  const target = new URL(location, root);
  if (!target.href.startsWith(root + "/"))
    throw Error("Unexpected upload URL.");
  for (let offset = 0; offset < bytes.length;) {
    const chunk = bytes.slice(offset, offset + 1024 * 1024);
    const result = await fetch(target.href, {
      method: "PATCH",
      credentials: "include",
      headers: {
        "Tus-Resumable": "1.0.0",
        "Upload-Offset": String(offset),
        "Content-Type": "application/offset+octet-stream",
      },
      body: chunk.buffer,
    });
    offset += chunk.length;
    if (!result.ok || Number(result.headers.get("upload-offset")) !== offset)
      throw Error("Upload interrupted.");
  }
}
