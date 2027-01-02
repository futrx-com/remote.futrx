import { DesktopOnly, WebOnly } from "@/core/ui/web/PlatformBoundary";
import { useDesktop } from "@/core/hooks/useDesktop.web.ts";
import { useLocalAuthController } from "@/modules/auth/hooks/useLocalAuthController.web.ts";
import type { LoginMode } from "@/modules/auth/models/auth.ts";
import { Key, Loader } from "@/core/ui/web/icons.tsx";
import { TwoFactorChallengeStep } from "@/modules/auth/ui/web/TwoFactorChallengeStep.tsx";

export function LoginScreen({
  mode,
  adminEmail,
  localAdminConfigured,
  googleOAuthEnabled,
  appleOAuthEnabled = false,
  onSuccess,
}: {
  mode: LoginMode;
  adminEmail: string;
  localAdminConfigured: boolean;
  googleOAuthEnabled: boolean;
  appleOAuthEnabled?: boolean;
  onSuccess: () => Promise<void>;
}) {
  const {
    confirmation,
    email,
    error,
    errorEmail,
    googleURL,
    oauthError,
    password,
    setConfirmation,
    setEmail,
    setPassword,
    setup,
    setupToken,
    submit,
    submitting,
    browserSignIn,
    challenge,
  } = useLocalAuthController({ mode, adminEmail, onSuccess });
  // A first-boot claim is authorised solely by the token printed to the
  // server terminal. Without one there is nothing to submit, so offer the
  // instructions rather than a form that can only be rejected.
  const awaitingSetupToken = mode === "claim" && !setupToken;
  const title = awaitingSetupToken
    ? "Finish setup from the server terminal"
    : mode === "claim"
      ? "Create your admin account"
      : mode === "legacy-setup"
        ? "Secure your admin account"
        : "Sign in to Remote";
  const description = awaitingSetupToken
    ? "No one has set up this server yet. Find the person who installed it and ask them to look at the server\u2019s terminal window for a one-time setup link \u2014 if they don\u2019t see one, they can type \u0060sudo remote setup-token\u0060 there to get a new one."
    : mode === "claim"
      ? "This email and password will be the private administrator login for this server."
      : mode === "legacy-setup"
        ? "Create a local password so Google is no longer required for administrator access."
        : !localAdminConfigured
          ? "The existing administrator must sign in with Google once, then create a local password."
          : "Administrators use their local password. Invited users sign in with Google.";

  const desktop = useDesktop();
  // Google and Apple refuse to sign in inside an app window, so the desktop
  // app sends them through the system browser.
  const providers = (["google", "apple"] as const).filter((provider) =>
    provider === "google" ? googleOAuthEnabled : appleOAuthEnabled,
  );

  const divider = localAdminConfigured && (
    <div className="flex items-center gap-3 text-[11px] text-ink-400">
      <span className="h-px flex-1 bg-tint-strong" /> invited users{" "}
      <span className="h-px flex-1 bg-tint-strong" />
    </div>
  );
  if (challenge.pending) {
    return (
      <div className="app-shell overflow-y-auto grid place-items-center bg-app text-ink-100 p-5">
        <TwoFactorChallengeStep
          code={challenge.code}
          error={challenge.error}
          submitting={challenge.submitting}
          onCodeChange={challenge.setCode}
          onSubmit={challenge.submit}
          onCancel={challenge.cancel}
        />
      </div>
    );
  }

  return (
    <div className="app-shell overflow-y-auto grid place-items-center bg-app text-ink-100 p-5">
      <div className="w-full max-w-sm space-y-5 py-6">
        <div className="flex flex-col items-center gap-3 text-center">
          {setup ? (
            <Key className="w-8 h-8 text-accent-blue" />
          ) : (
            <img src="/brand-mark.png" alt="" className="mx-auto size-10" />
          )}
          <div>
            <div className="text-2xl tracking-tight font-semibold">{title}</div>
            <div className="text-sm text-ink-300 mt-1.5 leading-relaxed">
              {description}
            </div>
          </div>
        </div>

        {!awaitingSetupToken && (setup || localAdminConfigured) && (
          <form onSubmit={submit} className="space-y-3">
            <label className="block space-y-1.5">
              <span className="text-xs text-ink-300">Admin email</span>
              <input
                type="email"
                value={email}
                readOnly={mode === "legacy-setup"}
                onInput={(event) =>
                  setEmail((event.currentTarget as HTMLInputElement).value)
                }
                autoComplete="username"
                className="w-full h-11 rounded-md bg-surface border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue read-only:opacity-70"
              />
            </label>
            <label className="block space-y-1.5">
              <span className="text-xs text-ink-300">Password</span>
              <input
                type="password"
                value={password}
                onInput={(event) =>
                  setPassword((event.currentTarget as HTMLInputElement).value)
                }
                autoComplete={setup ? "new-password" : "current-password"}
                minLength={setup ? 12 : undefined}
                className="w-full h-11 rounded-md bg-surface border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
              />
            </label>
            {setup && (
              <label className="block space-y-1.5">
                <span className="text-xs text-ink-300">Confirm password</span>
                <input
                  type="password"
                  value={confirmation}
                  onInput={(event) =>
                    setConfirmation(
                      (event.currentTarget as HTMLInputElement).value,
                    )
                  }
                  autoComplete="new-password"
                  minLength={12}
                  className="w-full h-11 rounded-md bg-surface border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
                />
              </label>
            )}
            <button
              type="submit"
              disabled={submitting}
              className="btn btn-primary btn-lg btn-block disabled:opacity-50 inline-flex items-center justify-center gap-2"
            >
              {submitting && <Loader className="w-4 h-4 animate-spin" />}
              {setup ? "Create admin account" : "Sign in as administrator"}
            </button>
          </form>
        )}

        {mode === "login" && (
          <>
            <DesktopOnly>
              {providers.length > 0 && divider}
              {providers.map((provider) => (
                <button
                  key={provider}
                  type="button"
                  onClick={() => void browserSignIn.start(provider)}
                  className={providerButton}
                >
                  {provider === "google" && <GoogleG className="w-4 h-4" />}
                  Sign in with {provider === "google" ? "Google" : "Apple"}
                </button>
              ))}
            </DesktopOnly>
            <WebOnly>
              {googleOAuthEnabled && (
                <>
                  {divider}
                  <a href={googleURL} className={providerButton}>
                    <GoogleG className="w-4 h-4" /> Sign in with Google
                  </a>
                </>
              )}
            </WebOnly>
          </>
        )}

        {browserSignIn.code && (
          <div
            className="rounded-lg border border-line bg-surface p-3 text-center text-xs text-ink-300"
            role="status"
          >
            Enter this code in your browser to continue
            <div className="my-2 font-mono text-xl tracking-widest text-ink-50">
              {browserSignIn.code}
            </div>
            <button
              type="button"
              onClick={browserSignIn.cancel}
              className="underline hover:text-ink-100"
            >
              Cancel
            </button>
          </div>
        )}

        {browserSignIn.error && (
          <div className="text-xs text-accent-red" role="alert">
            {browserSignIn.error}
          </div>
        )}

        {(error || oauthError) && (
          <div className="text-xs text-accent-red bg-accent-red/10 border border-accent-red/30 rounded-lg p-3 leading-relaxed">
            {error ||
              (oauthError === "not-invited"
                ? `${errorEmail || "That account"} is not invited to this server.`
                : oauthError === "admin-password"
                  ? "The administrator must sign in with the local password."
                  : `Login error: ${oauthError}`)}
          </div>
        )}

        {mode === "claim" && (
          <div className="text-[11px] text-ink-400 text-center leading-relaxed">
            Your password is stored only as a salted Argon2id hash. It cannot be
            recovered or displayed.
          </div>
        )}

        <DesktopOnly>
          <button
            type="button"
            onClick={desktop.changeServer}
            className="block w-full text-center text-xs text-ink-400 underline hover:text-ink-100"
          >
            Switch account
          </button>
        </DesktopOnly>
      </div>
    </div>
  );
}

const providerButton =
  "inline-flex items-center justify-center gap-2.5 w-full bg-white hover:bg-ink-50 text-ink-800 font-medium text-sm rounded-md px-4 h-11";

function GoogleG(props: { className?: string }) {
  return (
    <svg viewBox="0 0 48 48" className={props.className}>
      <path
        fill="#FFC107"
        d="M43.6 20.5H42V20H24v8h11.3c-1.6 4.7-6.1 8-11.3 8-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.9 1.2 8 3l5.7-5.7C33.8 6.2 29.1 4 24 4 13 4 4 13 4 24s9 20 20 20 20-9 20-20c0-1.3-.1-2.4-.4-3.5z"
      />
      <path
        fill="#FF3D00"
        d="M6.3 14.7l6.6 4.8C14.6 16 19 13 24 13c3.1 0 5.9 1.2 8 3l5.7-5.7C33.8 6.2 29.1 4 24 4 16.3 4 9.6 8.4 6.3 14.7z"
      />
      <path
        fill="#4CAF50"
        d="M24 44c5 0 9.6-1.9 13.1-5l-6-5c-2 1.5-4.5 2.4-7.1 2.4-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z"
      />
      <path
        fill="#1976D2"
        d="M43.6 20.5H42V20H24v8h11.3c-.8 2.3-2.2 4.3-4.2 5.7l6 5c-.4.4 6.4-4.7 6.4-14.7 0-1.3-.1-2.4-.4-3.5z"
      />
    </svg>
  );
}
