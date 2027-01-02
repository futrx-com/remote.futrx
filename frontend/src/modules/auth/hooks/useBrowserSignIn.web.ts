import { useEffect, useState } from "react";
import { browserSignInService } from "@/modules/auth/services/authService.ts";
import { desktopService } from "@/core/services/desktopService.ts";
import { messageOf } from "@/core/errors/messageOf.ts";
import type {
  SignInAttempt,
  SignInProvider,
} from "@/modules/auth/models/auth.ts";

const POLL_MS = 1_800;

/** Google or Apple sign-in finished in the system browser. */
export function useBrowserSignIn({
  onSignedIn,
  onTwoFactorRequired,
}: {
  onSignedIn: () => Promise<void>;
  onTwoFactorRequired: () => void;
}) {
  const [started, setStarted] = useState<
    (SignInAttempt & { provider: SignInProvider }) | null
  >(null);
  const [error, setError] = useState("");

  async function start(provider: SignInProvider) {
    setError("");
    try {
      const attempt = await browserSignInService.start(provider);
      setStarted({ ...attempt, provider });
      desktopService.openExternal(
        `${location.origin}/auth/${provider}/login?attempt=${encodeURIComponent(attempt.id)}`,
      );
    } catch (cause) {
      setError(messageOf(cause, "Sign-in could not start."));
    }
  }

  useEffect(() => {
    if (!started) return;
    let active = true;
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      if (!started) return;
      try {
        const progress = await browserSignInService.poll(
          started.provider,
          started,
        );
        if (!active) return;
        if (progress.pending) {
          timer = setTimeout(poll, POLL_MS);
          return;
        }
        setStarted(null);
        if (progress.twoFactorRequired) onTwoFactorRequired();
        else if (progress.authenticated) await onSignedIn();
      } catch (cause) {
        if (!active) return;
        setStarted(null);
        setError(messageOf(cause, "Sign-in failed."));
      }
    }
    timer = setTimeout(poll, POLL_MS);
    return () => {
      active = false;
      clearTimeout(timer);
    };
  }, [started]);

  return {
    code: started?.code ?? null,
    error,
    start,
    cancel: () => setStarted(null),
  };
}
