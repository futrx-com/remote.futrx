import { useCallback, useEffect, useRef, useState } from "react";
import { AppState, Platform } from "react-native";
import { nativePush } from "@/modules/notifications/state/nativePush";

type Blocker =
  "unsupported" | "unconfigured-build" | "permission" | "server-disabled";
type Status = "loading" | "blocked" | "on" | "off";

export type NativePush = ReturnType<typeof useNativePush>;

export function useNativePush(origin: string, account: string) {
  const [status, setStatus] = useState<Status>("loading");
  const [blocker, setBlocker] = useState<Blocker>();
  const [working, setWorking] = useState<"settings" | "test">();
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const pending = useRef(false);

  const refresh = useCallback(async () => {
    try {
      let reason: Blocker | undefined;
      if (Platform.OS === "web") reason = "unsupported";
      else if (!nativePush.available()) reason = "unconfigured-build";
      else if (!(await nativePush.configured(origin)))
        reason = "server-disabled";
      const owns = !reason && (await nativePush.owns(origin, account));
      if (owns && !(await nativePush.permission())) reason = "permission";
      setBlocker(reason);
      setStatus(reason ? "blocked" : owns ? "on" : "off");
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
      setStatus("blocked");
    }
  }, [origin, account]);

  useEffect(() => {
    void refresh();
    const listener = AppState.addEventListener("change", (state) => {
      if (state === "active" && !pending.current) void refresh();
    });
    return () => listener.remove();
  }, [refresh]);

  async function run(
    kind: "settings" | "test",
    action: () => Promise<void>,
    success: string,
  ) {
    if (pending.current) return;
    pending.current = true;
    setWorking(kind);
    setError("");
    setNotice("");
    try {
      await action();
      setNotice(success);
    } catch (cause) {
      setError(cause instanceof Error ? cause.message : String(cause));
    } finally {
      if (kind === "settings") await refresh();
      pending.current = false;
      setWorking(undefined);
    }
  }

  return {
    status,
    blocker,
    busy: working === "settings",
    testing: working === "test",
    error,
    notice,
    enable: () =>
      run(
        "settings",
        () => nativePush.enable(origin, account),
        "This device will now receive notifications.",
      ),
    disable: () =>
      run(
        "settings",
        () => nativePush.disable(origin, account),
        "Notifications are off on this device.",
      ),
    sendTest: () =>
      run(
        "test",
        () => nativePush.test(origin, account),
        "Test notification sent to this device.",
      ),
  };
}
