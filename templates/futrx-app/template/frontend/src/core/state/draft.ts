// Text that is being typed survives an update, a closed app and an empty battery.
const START = "draft:";

export function savedDraft<T>(name: string): T | null {
  try {
    return JSON.parse(localStorage.getItem(START + name) ?? "null");
  } catch {
    return null;
  }
}

export function saveDraft(name: string, value: unknown) {
  try {
    value === null ? localStorage.removeItem(START + name) : localStorage.setItem(START + name, JSON.stringify(value));
  } catch {
    // Private browsing or a full phone: it stays on the screen only.
  }
}
