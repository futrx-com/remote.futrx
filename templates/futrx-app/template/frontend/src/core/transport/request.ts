// Requests: ask once, get one answer. stream.ts and socket.ts are for connections that stay open.
export class RequestError extends Error {
  code: string;

  constructor(message: string, code: string) {
    super(message);
    this.name = "RequestError";
    this.code = code;
  }
}

export interface Answer<T> {
  data: T;
  savedAt: string | null; // Set when this is the last saved answer, because the server could not be reached.
}

export async function ask(path: string, options: RequestInit): Promise<Response> {
  let response: Response;
  try {
    // Without a sign-in, Remote answers with a redirect to its own page.
    response = await fetch(path, { ...options, redirect: "manual" });
  } catch {
    // Also when it took longer than it may.
    throw new RequestError("No connection. Check your internet and try again.", "offline");
  }
  if (response.type === "opaqueredirect" || response.status === 401) {
    throw new RequestError("You were signed out. Reload the app to sign in again.", "signed_out");
  }
  if (!response.ok) {
    const problem = await response.json().catch(() => null);
    throw new RequestError(problem?.error?.message ?? "The server didn't answer. Try again in a moment.", problem?.error?.code ?? "unreachable");
  }
  return response;
}

export async function read<T>(path: string): Promise<Answer<T>> {
  const response = await ask(path, {});
  const date = response.headers.get("x-saved-at");
  return { data: await response.json(), savedAt: date };
}

export async function send<T = unknown>(method: "POST" | "PUT" | "DELETE", path: string, body?: unknown, patience?: number): Promise<T> {
  const limit = patience ? { signal: AbortSignal.timeout(patience) } : {};
  const response = await ask(path, body === undefined ? { method, ...limit } : { method, ...limit, headers: { "Content-Type": "application/json" }, body: JSON.stringify(body) });
  return response.json();
}

export async function upload<T = unknown>(path: string, form: FormData): Promise<T> {
  return (await ask(path, { method: "POST", body: form })).json();
}

export async function download(path: string): Promise<Blob> {
  return (await ask(path, {})).blob();
}
