// A database on this device, for more than a few words: files, recordings, or data that must never leave it.
// It is lost with the device, and iPhones can clear it. Say so to the user when nothing else has a copy.
const DATABASE = "device";
const STORE = "values";

function open(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    const request = indexedDB.open(DATABASE, 1);
    request.onupgradeneeded = () => request.result.createObjectStore(STORE);
    request.onsuccess = () => resolve(request.result);
    request.onerror = () => reject(new Error("This device can't keep data for the app."));
  });
}

async function run<T>(mode: IDBTransactionMode, action: (store: IDBObjectStore) => IDBRequest<T>): Promise<T> {
  const database = await open();
  try {
    return await new Promise((resolve, reject) => {
      const change = database.transaction(STORE, mode);
      const request = action(change.objectStore(STORE));
      change.oncomplete = () => resolve(request.result); // Only now is it really saved.
      change.onabort = () => reject(new Error(change.error?.name === "QuotaExceededError" ? "This device has no room left." : "This couldn't be saved on this device."));
    });
  } finally {
    database.close();
  }
}

export const deviceStore = {
  get: <T>(key: string): Promise<T | undefined> => run("readonly", (store) => store.get(key)),
  set: (key: string, value: unknown): Promise<unknown> => run("readwrite", (store) => store.put(value, key)),
  remove: (key: string): Promise<unknown> => run("readwrite", (store) => store.delete(key)),
  keys: async (): Promise<string[]> => (await run("readonly", (store) => store.getAllKeys())).map(String)
};
