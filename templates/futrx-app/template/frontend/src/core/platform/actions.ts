// Small things a device can do. Each does the best that is possible where it runs, and says so if that is nothing.
import { wasCancelled } from "#core/platform/device.ts";

export async function copy(text: string): Promise<void> {
  try {
    await navigator.clipboard.writeText(text);
  } catch {
    throw new Error("Copying isn't allowed here.");
  }
}

// Opens the share menu. Where there is none, it copies the text or link instead. Returns what happened.
export async function share(data: ShareData): Promise<"shared" | "copied" | "cancelled"> {
  if (navigator.canShare?.(data)) {
    try {
      await navigator.share(data);
      return "shared";
    } catch (error) {
      if (wasCancelled(error)) {
        return "cancelled";
      }
      throw new Error("Sharing isn't possible right now.");
    }
  }
  await copy(data.url ?? data.text ?? data.title ?? "");
  return "copied";
}

// The number on the app's icon.
export function showCount(count: number): void {
  const change = count ? navigator.setAppBadge?.(count) : navigator.clearAppBadge?.();
  change?.catch(() => {}); // Not allowed until notifications are on.
}

// A short buzz. iPhones have none.
export const buzz = (pattern: number | number[] = 12) => void navigator.vibrate?.(pattern);

// Keeps the screen on until the returned function is called, also after switching apps and back.
export async function keepScreenOn(): Promise<() => void> {
  if (!navigator.wakeLock) {
    throw new Error("This device can't keep the screen on.");
  }
  let lock: WakeLockSentinel | null = await navigator.wakeLock.request("screen");
  const again = async () => {
    if (document.visibilityState === "visible") {
      lock = await navigator.wakeLock.request("screen").catch(() => null);
    }
  };
  document.addEventListener("visibilitychange", again);
  return () => {
    document.removeEventListener("visibilitychange", again);
    lock?.release().catch(() => {});
  };
}

export function location(): Promise<{ latitude: number; longitude: number; accuracy: number }> {
  return new Promise((resolve, reject) => {
    navigator.geolocation.getCurrentPosition(
      ({ coords }) => resolve({ latitude: coords.latitude, longitude: coords.longitude, accuracy: coords.accuracy }),
      ({ code }) => reject(new Error(code === 1 ? "The app isn't allowed to see where you are." : "Your location couldn't be found.")),
      { enableHighAccuracy: true, timeout: 15_000, maximumAge: 60_000 }
    );
  });
}

export function speak(text: string): void {
  speechSynthesis.cancel();
  speechSynthesis.speak(new SpeechSynthesisUtterance(text));
}

export async function toggleFullScreen(): Promise<void> {
  await (document.fullscreenElement ? document.exitFullscreen() : document.documentElement.requestFullscreen());
}
