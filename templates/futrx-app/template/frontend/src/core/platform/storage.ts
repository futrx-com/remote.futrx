// The space this app uses on the device.
const SAVED = "data"; // The service worker fills it with the latest answers of the server.

// Without this, a phone that runs out of space may delete what the app saved.
export async function keepSaved(): Promise<boolean> {
  return (await navigator.storage?.persisted?.()) || (await navigator.storage?.persist?.()) || false;
}

export async function usedSpace(): Promise<number> {
  return (await navigator.storage?.estimate?.())?.usage ?? 0;
}

// Removes the copies of your data on this device. The server has everything, except what still waits to be sent, which stays.
export async function clearSaved(): Promise<void> {
  await caches.delete(SAVED);
}
