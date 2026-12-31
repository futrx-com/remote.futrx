// Every start of the app and every return to it looks for a newer version.
import { toast } from "#core/state/messages.ts";
import { read } from "#core/transport/request.ts";

const HOUR = 3_600_000;
const mine = document.querySelector('meta[name="build"]')?.getAttribute("content");
let offered = "";

// When this version was built.
export const appVersion = () => document.querySelector('meta[name="built"]')?.getAttribute("content");

// Returns true if there is one.
export async function lookForUpdate(): Promise<boolean> {
  try {
    const { data } = await read<{ build: string }>("/api/app");
    if (!mine || !data.build || data.build === mine) {
      return false;
    }
    if (offered !== data.build) {
      offered = data.build;
      (await navigator.serviceWorker?.getRegistration())?.update().catch(() => {});
      toast("A new version is ready.", { stay: true, action: { label: "Update", run: () => window.location.reload() } });
    }
    return true;
  } catch {
    return false; // No connection. The next look will tell.
  }
}

export function startUpdates() {
  if ("serviceWorker" in navigator) {
    navigator.serviceWorker.register("/sw.js").catch((error) => console.warn("The app can't open without a connection:", error.message));
  }
  const look = () => document.visibilityState === "visible" && lookForUpdate();
  look();
  document.addEventListener("visibilitychange", look);
  setInterval(look, HOUR);
}
