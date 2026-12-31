// Putting the app on the home screen. Chrome and Edge offer a button; iPhones only allow it from the Share menu.
import { framed, installed, iPhone } from "#core/platform/device.ts";

interface PromptEvent extends Event {
  prompt: () => Promise<{ outcome: string }>;
}

export type InstallOffer = "installed" | "framed" | "button" | "iphone" | "menu";

let prompt: PromptEvent | null = null;
let done = installed;
const listeners = new Set<() => void>();
const changed = () => listeners.forEach((listener) => listener());

export function installOffer(): InstallOffer {
  if (done) {
    return "installed";
  }
  return framed ? "framed" : prompt ? "button" : iPhone ? "iphone" : "menu";
}

export function subscribeInstall(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}

export async function install(): Promise<void> {
  const event = prompt;
  prompt = null; // It works only once.
  await event?.prompt();
  changed();
}

window.addEventListener("beforeinstallprompt", (event) => {
  event.preventDefault();
  prompt = event as PromptEvent;
  changed();
});
window.addEventListener("appinstalled", () => {
  prompt = null;
  done = true;
  changed();
});
