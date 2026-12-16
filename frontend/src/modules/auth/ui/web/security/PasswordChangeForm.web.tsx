import { usePasswordChangeForm } from "@/modules/auth/hooks/web/usePasswordChangeForm.web.ts";
import type { PasswordChangeInput } from "@/modules/auth/models/web/security.web.ts";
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
    <section class="rounded-lg border border-line bg-surface overflow-hidden">
      <header class="px-4 py-3 border-b border-line">
        <h3 class="text-[14.5px] font-semibold text-ink-50">Password</h3>
        <p class="text-[12px] text-ink-300 mt-1 leading-relaxed">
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
        class="p-3.5 space-y-3"
      >
        <fieldset disabled={busy} class="space-y-3">
          <label class="block space-y-1.5">
            <span class="text-xs text-ink-300">Current password</span>
            <input
              name="currentPassword"
              type="password"
              autoComplete="current-password"
              required
              class="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
            />
          </label>
          <label class="block space-y-1.5">
            <span class="text-xs text-ink-300">New password</span>
            <input
              name="newPassword"
              type="password"
              autoComplete="new-password"
              required
              class="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
            />
            <span class="block text-xs text-ink-400">
              Use at least {MIN_LOCAL_PASSWORD_LENGTH} characters.
            </span>
          </label>
          <label class="block space-y-1.5">
            <span class="text-xs text-ink-300">Confirm new password</span>
            <input
              name="confirmation"
              type="password"
              autoComplete="new-password"
              required
              class="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
            />
          </label>
          {twoFactorEnabled && (
            <label class="block space-y-1.5">
              <span class="text-xs text-ink-300">
                Authenticator code or recovery code
              </span>
              <input
                name="code"
                type="text"
                autoComplete="one-time-code"
                required
                class="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
              />
            </label>
          )}
          <button
            type="submit"
            disabled={busy}
            class="h-10 px-3 rounded-md bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[13px] font-medium disabled:opacity-50"
          >
            {busy ? "Changing password…" : "Change password"}
          </button>
        </fieldset>
        {error && (
          <div role="alert" class="text-xs text-accent-red">
            {error}
          </div>
        )}
        {success && (
          <div role="status" class="text-xs text-accent-green">
            Password changed. Your other sessions were signed out.
          </div>
        )}
      </form>
    </section>
  );
}
