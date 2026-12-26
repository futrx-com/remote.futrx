import { useEffect, useState } from "react";
import { desktopService } from "@/core/services/desktopService.ts";
import { messageOf } from "@/core/errors/messageOf.ts";

/** The desktop connect screen: reconnects to the saved server, or takes one. */
export function useServerConnection() {
  const [address, setAddress] = useState("");
  const [connecting, setConnecting] = useState(true);
  const [error, setError] = useState("");

  async function connect(target: string) {
    setConnecting(true);
    setError("");
    try {
      // On success the shell closes this window.
      await desktopService.connect(target);
    } catch (cause) {
      // The shell rejects with a plain message.
      setError(messageOf(cause, String(cause)));
      setConnecting(false);
    }
  }

  useEffect(() => {
    desktopService
      .savedServer()
      .then((saved) => {
        if (!saved) return setConnecting(false);
        setAddress(saved);
        return connect(saved);
      })
      .catch(() => setConnecting(false));
  }, []);

  return {
    address,
    setAddress,
    connecting,
    error,
    submit: () => connect(address),
  };
}
