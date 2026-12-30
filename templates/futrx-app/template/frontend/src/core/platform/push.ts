// Turning notifications on for this device. The browser gives the app an address to send them to, which the server keeps.
import { framed, installed, iPhone } from "#core/platform/device.ts";
import { read, send } from "#core/transport/request.ts";

const FLAG = "notifications-on";
const API = "/api/notifications";
const supported = "serviceWorker" in navigator && "PushManager" in window && "Notification" in window;

// on, off, blocked, or why it cannot work here: framed, install (iPhones only allow it for installed apps) or unsupported.
export type PushState = "on" | "off" | "blocked" | "framed" | "install" | "unsupported";

const bytes = (key: string) => Uint8Array.from(atob(key.replace(/-/g, "+").replace(/_/g, "/")), (character) => character.charCodeAt(0));
const text = (buffer: ArrayBuffer | null | undefined) => btoa(String.fromCharCode(...new Uint8Array(buffer ?? new ArrayBuffer(0)))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");

async function manager(): Promise<PushManager> {
  let timer = 0;
  const late = new Promise<never>((_, reject) => {
    timer = window.setTimeout(() => reject(new Error("The app isn't ready yet. Reload it and try again.")), 10_000);
  });
  return (await Promise.race([navigator.serviceWorker.ready, late]).finally(() => clearTimeout(timer))).pushManager;
}

function remember(on: boolean) {
  try {
    on ? localStorage.setItem(FLAG, "1") : localStorage.removeItem(FLAG);
  } catch {
    // Private browsing: it is simply not renewed by itself.
  }
}

function wanted(): boolean {
  try {
    return localStorage.getItem(FLAG) === "1";
  } catch {
    return false;
  }
}

export async function pushState(): Promise<PushState> {
  if (framed) {
    return "framed";
  }
  if (iPhone && !installed) {
    return "install";
  }
  if (!supported) {
    return "unsupported";
  }
  if (Notification.permission !== "granted") {
    return Notification.permission === "denied" ? "blocked" : "off";
  }
  const subscription = await (await manager()).getSubscription();
  return subscription && (await send<{ known: boolean }>("POST", `${API}/known`, { endpoint: subscription.endpoint })).known ? "on" : "off";
}

async function connect(): Promise<PushSubscription> {
  const { publicKey } = (await read<{ publicKey: string }>(API)).data;
  const push = await manager();
  let subscription = await push.getSubscription();
  // An address made with other keys is of no use to this server.
  if (subscription && text(subscription.options.applicationServerKey) !== publicKey) {
    await subscription.unsubscribe();
    subscription = null;
  }
  subscription ??= await push.subscribe({ userVisibleOnly: true, applicationServerKey: bytes(publicKey) });
  await send("POST", `${API}/subscribe`, subscription.toJSON());
  remember(true);
  return subscription;
}

// Has to start from a tap, or the phone does not show its question.
export async function turnPushOn(): Promise<void> {
  if ((await Notification.requestPermission()) !== "granted") {
    throw new Error("Notifications weren't allowed.");
  }
  const { endpoint } = await connect();
  await send("POST", `${API}/test`, { endpoint });
}

export async function turnPushOff(): Promise<void> {
  const subscription = await (await manager()).getSubscription();
  remember(false);
  if (subscription) {
    await send("POST", `${API}/unsubscribe`, { endpoint: subscription.endpoint });
    await subscription.unsubscribe();
  }
}

export async function testPush(): Promise<void> {
  const subscription = await (await manager()).getSubscription();
  await send("POST", `${API}/test`, { endpoint: subscription?.endpoint ?? "" });
}

// Phones sometimes drop or replace the address. Opening the app puts that right.
export async function renewPush(): Promise<void> {
  if (!framed && supported && wanted() && Notification.permission === "granted") {
    await connect();
  }
}
