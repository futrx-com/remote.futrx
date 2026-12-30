// Small things that belong to this device only, such as the size of a map. They are not on the server, not on the user's
// other devices, and gone when the app is removed. A choice the user would miss goes into useSetting instead.
const START = "device:";
const known = new Map<string, unknown>();
const listeners = new Set<() => void>();

export function deviceValue<T>(name: string, usual: T): T {
  if (!known.has(name)) {
    let saved: string | null = null;
    try {
      saved = localStorage.getItem(START + name);
      known.set(name, saved === null ? usual : JSON.parse(saved));
    } catch {
      known.set(name, usual);
    }
  }
  return known.get(name) as T;
}

export function saveDeviceValue(name: string, value: unknown) {
  known.set(name, value);
  try {
    localStorage.setItem(START + name, JSON.stringify(value));
  } catch {
    // Private browsing or a full phone: it lasts until the app closes.
  }
  listeners.forEach((listener) => listener());
}

export function subscribeDeviceValues(listener: () => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
