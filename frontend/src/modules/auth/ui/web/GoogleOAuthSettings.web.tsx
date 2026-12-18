import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useGoogleOAuthSettingsController } from "@/modules/auth/hooks/useGoogleOAuthSettingsController.ts";
import { Check, ExternalLink, Key, Loader } from "@/core/ui/web/icons.web.tsx";

export function GoogleOAuthSettings() {
  const { auth } = useAuthContext();
  const {
    clientId,
    clientSecret,
    error,
    loading,
    save,
    saving,
    setClientId,
    setClientSecret,
    settings,
  } = useGoogleOAuthSettingsController(auth.refresh);

  return (
    <section className="rounded-card border border-line bg-surface overflow-hidden">
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="h-9 w-9 rounded-md bg-tint border border-line grid place-items-center flex-none">
          <Key className="w-4 h-4 text-ink-200" />
        </div>
        <div className="flex-1 min-w-0">
          <div className="flex items-center gap-2">
            <div className="text-[14.5px] font-semibold text-ink-50">
              Google sign-in for users
            </div>
            {loading ? (
              <Loader className="w-3.5 h-3.5 text-ink-300 animate-spin" />
            ) : settings?.configured ? (
              <span className="inline-flex items-center gap-1 text-[11px] text-accent-green">
                <Check className="w-3.5 h-3.5" /> configured
              </span>
            ) : (
              <span className="text-[11px] text-accent-yellow">
                required before inviting users
              </span>
            )}
          </div>
          <div className="text-[12px] text-ink-300 mt-1 leading-relaxed">
            Administrators use the local password. Invited users use these
            Google OAuth credentials.
          </div>
        </div>
      </header>

      <form onSubmit={save} className="p-3 space-y-3">
        <div className="rounded-md border border-line bg-tint p-2.5 text-[12px] text-ink-300 leading-relaxed">
          Create an OAuth 2.0{" "}
          <span className="text-ink-100">Web application</span> in Google Cloud
          and add this authorized redirect URI:
          <code className="block mt-2 break-all rounded bg-inset border border-line px-2.5 py-2 text-[11.5px] text-ink-100">
            {settings?.redirectUrl || `${location.origin}/auth/google/callback`}
          </code>
          <a
            href="https://console.cloud.google.com/apis/credentials"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 mt-2 text-accent-blue hover:underline"
          >
            Open Google Cloud credentials{" "}
            <ExternalLink className="w-3.5 h-3.5" />
          </a>
        </div>

        <label className="block space-y-1.5">
          <span className="text-xs text-ink-300">Google client ID</span>
          <input
            type="text"
            value={clientId}
            onInput={(event) =>
              setClientId((event.currentTarget as HTMLInputElement).value)
            }
            autoComplete="off"
            spellCheck={false}
            className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
          />
        </label>
        <label className="block space-y-1.5">
          <span className="text-xs text-ink-300">Google client secret</span>
          <input
            type="password"
            value={clientSecret}
            onInput={(event) =>
              setClientSecret((event.currentTarget as HTMLInputElement).value)
            }
            placeholder={
              settings?.configured
                ? "Enter a new secret to replace the current one"
                : "Client secret"
            }
            autoComplete="new-password"
            className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 placeholder:text-ink-400 focus:outline-none focus:border-accent-blue"
          />
        </label>
        {error && <div className="text-xs text-accent-red">{error}</div>}
        <button
          type="submit"
          disabled={saving || loading}
          className="btn btn-primary disabled:opacity-50 inline-flex items-center gap-2"
        >
          {saving && <Loader className="w-3.5 h-3.5 animate-spin" />}
          {settings?.configured
            ? "Update Google sign-in"
            : "Save Google sign-in"}
        </button>
      </form>
    </section>
  );
}
