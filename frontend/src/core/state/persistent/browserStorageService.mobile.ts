// The mobile counterpart of the web app's guarded localStorage. Reads have to
// answer synchronously, so values are held in memory, filled from device
// storage at startup and written through on every change.
import AsyncStorage from "@react-native-async-storage/async-storage";

const PREFIX = "remote.pref:";

class BrowserStorageService {
  private readonly values = new Map<string, string>();

  readonly ready = this.hydrate();

  readString(key: string): string | null {
    return this.values.get(key) ?? null;
  }

  writeString(key: string, value: string): void {
    this.values.set(key, value);
    void AsyncStorage.setItem(PREFIX + key, value).catch(() => {});
  }

  removeString(key: string): void {
    this.values.delete(key);
    void AsyncStorage.removeItem(PREFIX + key).catch(() => {});
  }

  readBool(key: string): boolean {
    return this.readString(key) === "true";
  }

  writeBool(key: string, value: boolean): void {
    this.writeString(key, value ? "true" : "false");
  }

  readJson(key: string): unknown {
    const raw = this.readString(key);
    if (!raw) return null;
    try {
      return JSON.parse(raw);
    } catch {
      return null;
    }
  }

  writeJson(key: string, value: unknown): void {
    try {
      this.writeString(key, JSON.stringify(value));
    } catch {}
  }

  private async hydrate(): Promise<void> {
    try {
      const keys = (await AsyncStorage.getAllKeys()).filter((key) =>
        key.startsWith(PREFIX),
      );
      for (const key of keys) {
        const value = await AsyncStorage.getItem(key);
        const name = key.slice(PREFIX.length);
        // A write made while loading is newer than what is on disk.
        if (value !== null && !this.values.has(name))
          this.values.set(name, value);
      }
    } catch {}
  }
}

export const browserStorageService = new BrowserStorageService();
