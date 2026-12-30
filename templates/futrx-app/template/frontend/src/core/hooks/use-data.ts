import { useCallback, useSyncExternalStore } from "react";

import { current, type Data, subscribe } from "#core/state/data.ts";

// const { value, error, savedAt } = useData<Note[]>("/api/notes");
export function useData<T>(path: string): Data<T> {
  const listen = useCallback((listener: () => void) => subscribe(path, listener), [path]);
  return useSyncExternalStore(listen, () => current(path)) as Data<T>;
}
