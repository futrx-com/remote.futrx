import { usePasswordChangeForm } from "@/modules/auth/hooks/usePasswordChangeForm.web.ts";
import type { PasswordChangeInput } from "@/modules/auth/models/security.ts";
import { MIN_LOCAL_PASSWORD_LENGTH } from "@/modules/auth/constants/auth.ts";

export function PasswordChangeForm({
  twoFactorEnabled,
  changePassword,
}: {
  twoFactorEnabled: boolean;
  changePassword: (input: PasswordChangeInput) => Promise<void>;
}) {
  const { formRef, submit, busy, error, success } = usePasswordChangeForm({
    twoFactorEnabled,
    changePassword,
  });
  return (
    <section className="rounded-lg border border-line bg-surface overflow-hidden">
      <header className="px-4 py-3 border-b border-line">
        <h3 className="text-[14.5px] font-semibold text-ink-50">Password</h3>
        <p className="text-[12px] text-ink-300 mt-1 leading-relaxed">
          Changing your password signs out your other sessions. This browser
          stays signed in.
        </p>
      </header>
      <form
        ref={formRef}
        noValidate
        aria-busy={busy}
        onSubmit={(event) => {
          event.preventDefault();
          void submit(event.currentTarget);
        }}
        className="p-3.5 space-y-3"
      >
        <fieldset disabled={busy} className="space-y-3">
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">Current password</span>
            <input
              name="currentPassword"
              type="password"
              autoComplete="current-password"
              required
              className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
            />
          </label>
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">New password</span>
            <input
              name="newPassword"
              type="password"
              autoComplete="new-password"
              required
              className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
            />
            <span className="block text-xs text-ink-400">
              Use at least {MIN_LOCAL_PASSWORD_LENGTH} characters.
            </span>
          </label>
          <label className="block space-y-1.5">
            <span className="text-xs text-ink-300">Confirm new password</span>
            <input
              name="confirmation"
              type="password"
              autoComplete="new-password"
              required
              className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
            />
          </label>
          {twoFactorEnabled && (
            <label className="block space-y-1.5">
              <span className="text-xs text-ink-300">
                Authenticator code or recovery code
              </span>
              <input
                name="code"
                type="text"
                autoComplete="one-time-code"
                required
                className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
              />
            </label>
          )}
          <button
            type="submit"
            disabled={busy}
            className="h-10 px-3 rounded-md bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[13px] font-medium disabled:opacity-50"
          >
            {busy ? "Changing password…" : "Change password"}
          </button>
        </fieldset>
        {error && (
          <div role="alert" className="text-xs text-accent-red">
            {error}
          </div>
        )}
        {success && (
          <div role="status" className="text-xs text-accent-green">
            Password changed. Your other sessions were signed out.
          </div>
        )}
      </form>
    </section>
  );
}
