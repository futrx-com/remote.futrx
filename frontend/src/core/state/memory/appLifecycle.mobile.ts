import { AppState } from "react-native";

class AppLifecycleService {
  readonly isVisible = (): boolean => AppState.currentState === "active";

  readonly isFocused = (): boolean => this.isVisible();

  subscribe(listener: () => void): () => void {
    const subscription = AppState.addEventListener("change", listener);
    return () => subscription.remove();
  }
}

export const appLifecycleService = new AppLifecycleService();
