import { useInitialPasswordChange } from "@/modules/auth/hooks/useInitialPasswordChange.ts";
import { useState } from "preact/hooks";
import { localAuthService } from "@/modules/auth/services/authService.ts";
import type { LoginMode } from "@/modules/auth/models/auth.ts";
import { localAuthFormState } from "@/modules/auth/services/localAuthFormState.ts";
import { returnUrlPolicy } from "@/modules/auth/services/returnUrlPolicy.ts";
import { usePendingTwoFactorChallenge } from "@/modules/auth/hooks/usePendingTwoFactorChallenge.ts";
import { useSetupToken } from "@/modules/auth/hooks/useSetupToken.ts";

interface LocalAuthControllerOptions {
  mode: LoginMode;
  adminEmail: string;
  onSuccess: () => Promise<void>;
}

export function useLocalAuthController({
  mode,
  adminEmail,
  onSuccess,
}: LocalAuthControllerOptions) {
  ////////////////
  // Local State
  ////////////////
  const setupToken = useSetupToken();
  const [email, setEmail] = useState(mode === "legacy-setup" ? adminEmail : "");
  const [password, setPassword] = useState("");
  const [confirmation, setConfirmation] = useState("");
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const setup = localAuthFormState.isSetup(mode);

  ////////////////
  // Global State
  ////////////////
  const params = new URLSearchParams(location.search);
  const oauthError = params.get("error");
  const errorEmail = params.get("email") ?? "";
  const returnTo = returnUrlPolicy.safeTarget(
    params.get("return_to") ?? "",
    location.origin,
  );

  // A password or Google login can come back asking for a second factor
  // instead of completing outright. The Google callback signals the same
  // thing via a `?twoFactorRequired=1` redirect, since it has no JSON
  // response to branch on.
  const twoFactorChallenge = usePendingTwoFactorChallenge({
    initiallyPending:
      mode === "login" && params.get("twoFactorRequired") === "1",
    onVerified: completeLogin,
  });

  ////////////////
  // Handlers
  ////////////////
  const initialPassword = useInitialPasswordChange({
    initiallyPending:
      mode === "login" && params.get("passwordChangeRequired") === "1",
    onSignedIn: completeLogin,
    onTwoFactorRequired: twoFactorChallenge.begin,
    onExpired: setError,
  });
  async function submit(event: Event) {
    event.preventDefault();
    const submission = localAuthFormState.prepareSubmission({
      mode,
      email,
      password,
      confirmation,
    });
    if (!submission.valid) {
      setError(submission.error);
      return;
    }

    setSubmitting(true);
    setError(null);
    try {
      if (setup) {
        await localAuthService.claim(submission.email, password, setupToken);
        await onSuccess();
        return;
      }
      const result = await localAuthService.login(submission.email, password);
      if (result.outcome === "password-change") {
        setPassword("");
        initialPassword.begin();
        return;
      }
      if (result.outcome === "two-factor") {
        twoFactorChallenge.begin();
        return;
      }
      await completeLogin();
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setSubmitting(false);
    }
  }

  async function completeLogin() {
    await onSuccess();
    if (returnTo) location.assign(returnTo);
  }

  return {
    confirmation,
    email,
    error,
    errorEmail,
    googleURL: `/auth/google/login${returnTo ? `?return_to=${encodeURIComponent(returnTo)}` : ""}`,
    oauthError,
    password,
    setConfirmation,
    setEmail,
    setPassword,
    setup,
    setupToken,
    submit,
    submitting,
    initialPassword,
    challenge: {
      cancel: twoFactorChallenge.cancel,
      code: twoFactorChallenge.code,
      error: twoFactorChallenge.error,
      pending: twoFactorChallenge.pending,
      setCode: twoFactorChallenge.setCode,
      submit: twoFactorChallenge.submit,
      submitting: twoFactorChallenge.submitting,
    },
  };
}
