import { browserStorageService } from "../platform/browserStorageService.ts";

const DEVICE_KEY = "remote.browser.device";
let currentDeviceId: string | undefined;

export function browserDeviceId(): string | undefined {
  if (currentDeviceId) return currentDeviceId;
  const existing = browserStorageService.readString(DEVICE_KEY);
  if (existing) {
    currentDeviceId = existing;
    return currentDeviceId;
  }

  currentDeviceId = globalThis.crypto?.randomUUID?.();
  if (currentDeviceId) browserStorageService.writeString(DEVICE_KEY, currentDeviceId);
  return currentDeviceId;
}
