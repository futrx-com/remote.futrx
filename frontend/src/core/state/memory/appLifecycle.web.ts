// Whether the person is looking at the app, and when they come back to it.
class AppLifecycleService {
  readonly isVisible = (): boolean => document.visibilityState === "visible";

  /** Visible and in front, not merely on screen behind another window. */
  readonly isFocused = (): boolean => this.isVisible() && document.hasFocus();

  /** Runs on focus, on every visibility change, and on regaining the network. */
  subscribe(listener: () => void): () => void {
    window.addEventListener("focus", listener);
    window.addEventListener("online", listener);
    document.addEventListener("visibilitychange", listener);
    return () => {
      window.removeEventListener("focus", listener);
      window.removeEventListener("online", listener);
      document.removeEventListener("visibilitychange", listener);
    };
  }
}

export const appLifecycleService = new AppLifecycleService();
