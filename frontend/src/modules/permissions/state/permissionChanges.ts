// Tells every open permission check that an assignment was just edited.
const listeners = new Set<() => void>();

export const permissionChanges = {
  announce(): void {
    listeners.forEach((listener) => listener());
  },
  subscribe(listener: () => void): () => void {
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  },
};
