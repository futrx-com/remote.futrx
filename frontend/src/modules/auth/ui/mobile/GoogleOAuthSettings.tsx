import { Linking } from "react-native";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useGoogleOAuthSettingsController } from "@/modules/auth/hooks/useGoogleOAuthSettingsController.ts";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile.ts";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

const inputClass =
  "w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100";

export function GoogleOAuthSettings() {
  const { auth } = useAuthContext();
  const { origin } = useMobileRemote();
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
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <Div className="h-9 w-9 flex-none items-center justify-center rounded-md border border-line bg-tint">
          <Ico name="Key" className="h-4 w-4 text-ink-200" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Div className="flex flex-wrap items-center gap-2">
            <Span
              accessibilityRole="header"
              className="text-[14.5px] font-semibold text-ink-50"
            >
              Google sign-in for users
            </Span>
            {loading ? (
              <Ico name="Loader" className="h-3.5 w-3.5 text-ink-300" />
            ) : settings?.configured ? (
              <Div className="inline-flex items-center gap-1 text-[11px] text-accent-green">
                <Ico name="Check" className="h-3.5 w-3.5" />
                <Span>configured</Span>
              </Div>
            ) : (
              <Span className="text-[11px] text-accent-yellow">
                required before inviting users
              </Span>
            )}
          </Div>
          <Span className="mt-1 text-[12px] leading-relaxed text-ink-300">
            Administrators use the local password. Invited users use these
            Google OAuth credentials.
          </Span>
        </Div>
      </Div>

      <Div className="space-y-3 p-3">
        <Div className="rounded-md border border-line bg-tint p-2.5">
          <Span className="text-[12px] leading-relaxed text-ink-300">
            Create an OAuth 2.0{" "}
            <Span className="text-ink-100">Web application</Span> in Google
            Cloud and add this authorized redirect URI:
          </Span>
          <Div className="mt-2 rounded border border-line bg-inset px-2.5 py-2">
            <Span className="text-[11.5px] text-ink-100">
              {settings?.redirectUrl || `${origin()}/auth/google/callback`}
            </Span>
          </Div>
          <Button
            onClick={() =>
              void Linking.openURL(
                "https://console.cloud.google.com/apis/credentials",
              )
            }
            className="mt-2 inline-flex items-center gap-1 text-[12px] text-accent-blue"
          >
            <Span>Open Google Cloud credentials</Span>
            <Ico name="ExternalLink" className="h-3.5 w-3.5" />
          </Button>
        </Div>

        <Div className="space-y-1.5">
          <Span className="text-xs text-ink-300">Google client ID</Span>
          <Input
            value={clientId}
            onChangeText={setClientId}
            autoComplete="off"
            autoCapitalize="none"
            autoCorrect={false}
            spellCheck={false}
            className={inputClass}
          />
        </Div>
        <Div className="space-y-1.5">
          <Span className="text-xs text-ink-300">Google client secret</Span>
          <Input
            secureTextEntry
            value={clientSecret}
            onChangeText={setClientSecret}
            placeholder={
              settings?.configured
                ? "Enter a new secret to replace the current one"
                : "Client secret"
            }
            autoComplete="new-password"
            autoCapitalize="none"
            className={inputClass}
          />
        </Div>
        {!!error && <Span className="text-xs text-accent-red">{error}</Span>}
        <Button
          disabled={saving || loading}
          onClick={() => void save()}
          className={`${BTN_PRIMARY} self-start`}
        >
          {saving && <Ico name="Loader" className="h-3.5 w-3.5" />}
          <Span>
            {settings?.configured
              ? "Update Google sign-in"
              : "Save Google sign-in"}
          </Span>
        </Button>
      </Div>
    </Div>
  );
}
