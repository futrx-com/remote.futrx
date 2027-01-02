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

// A packaged FutrX app and its Remote extension share the same host handlers.
// Core selects the installation from this origin and checks the signed-in user.
interface BackendOptions {
  method?: string;
  body?: unknown;
  headers?: Record<string, string>;
  query?: Record<string, string | number | boolean | undefined>;
  signal?: AbortSignal;
}

function backendURL(path: string) {
  const segments = path.split("/");
  if (path && segments.some((part) => !part || part === "." || part === ".." || part.includes("\\"))) {
    throw new Error("Use a relative backend route");
  }
  return "/_remote/backend" + (path ? "/" + segments.map(encodeURIComponent).join("/") : "");
}

async function backendFetch(path: string, options: BackendOptions = {}) {
  const { method, body, query, signal } = options;
  const headers = new Headers(options.headers);
  headers.set("X-Remote-Backend", "1");
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined) params.set(key, String(value));
  }
  const data = body == null || typeof body === "string" ? body : JSON.stringify(body);
  if (body != null && typeof body !== "string" && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  const url = backendURL(path) + (params.size ? "?" + params : "");
  return fetch(url, { method: method ?? (body == null ? "GET" : "POST"), headers, body: data, signal, credentials: "same-origin", redirect: "error", cache: "no-store" });
}

async function backendCall<T>(path: string, options?: BackendOptions): Promise<T> {
  const response = await backendFetch(path, options);
  const data = response.headers.get("Content-Type")?.includes("json") ? await response.json().catch(() => null) : await response.text();
  if (!response.ok) {
    const message = typeof data === "string" ? data : data?.error;
    throw new Error(typeof message === "string" && message ? message : "Backend call failed (" + response.status + ")");
  }
  return data as T;
}

export const remote = { backend: { call: backendCall, fetch: backendFetch, describe: () => backendCall(""), url: backendURL } };
