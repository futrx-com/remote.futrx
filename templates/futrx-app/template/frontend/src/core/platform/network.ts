// "Online" only means there is a network. Whether the server answers shows when something loads.
export const isOnline = () => navigator.onLine;

export function subscribeNetwork(listener: () => void): () => void {
  window.addEventListener("online", listener);
  window.addEventListener("offline", listener);
  return () => {
    window.removeEventListener("online", listener);
    window.removeEventListener("offline", listener);
  };
}
