import { ChatSkeleton } from "@/modules/chat/ui/mobile/ChatSkeleton";
import { themeVars } from "@/styles/themeVars";
import { ShieldCheck } from "@/core/ui/mobile/icons";
import { palette } from "@/styles/theme";
import { Workspace } from "@/core/layouts/workspace/Workspace";
import type { AuthSlots } from "@/core/layouts/workspace/slots.mobile";
import type { SettingsTab } from "@/core/models/routes";
import type { PropsWithChildren } from "react";
import {
  ActivityIndicator,
  Image,
  Linking,
  Platform,
  Pressable,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import Svg, { Path } from "react-native-svg";
import { useMobileLogin } from "@/modules/auth/hooks/useMobileLogin";

const theme = palette.dark;

export default function Screen({
  tab,
  slots,
}: {
  tab?: SettingsTab;
  slots: AuthSlots;
}) {
  const login = useMobileLogin(tab);
  if (login.intro === null || login.restoring)
    return (
      <SafeAreaView style={[styles.shell, themeVars.dark]}>
        <ChatSkeleton />
      </SafeAreaView>
    );
  if (login.intro) return <slots.Welcome onFinish={login.finishIntro} />;

  if (login.signedIn && login.workspaceUrl)
    return (
      <Workspace
        url={login.workspaceUrl}
        onDisconnect={login.disconnect}
        slots={slots.workspace}
      />
    );

  return (
    <SafeAreaView style={styles.shell}>
      <ScrollView
        contentContainerStyle={styles.center}
        keyboardShouldPersistTaps="handled"
      >
        <View className="w-full max-w-sm gap-5 py-6">
          <View className="items-center gap-1.5">
            {login.pending ? (
              <View
                className="mb-1.5 w-14 h-14 rounded-lg border items-center justify-center"
                style={{
                  borderColor: theme.accentBorder,
                  backgroundColor: theme.accentRing,
                }}
              >
                <ShieldCheck color={theme.accent} size={24} />
              </View>
            ) : (
              <Image
                source={require("../../../../../public/brand-mark.png")}
                style={{ width: 40, height: 40, marginBottom: 6 }}
                accessibilityIgnoresInvertColors
              />
            )}
            <Text
              accessibilityRole="header"
              style={[
                styles.title,
                login.pending && {
                  fontSize: 20,
                  lineHeight: 28,
                  letterSpacing: 0,
                },
              ]}
            >
              {login.pending
                ? "Two-factor authentication"
                : "Sign in to Remote"}
            </Text>
            <Text
              style={[
                styles.description,
                login.pending && { fontSize: 12, lineHeight: 18 },
              ]}
            >
              {login.pending
                ? "Enter the 6-digit code from your authenticator app, or one of your recovery codes."
                : !login.methods
                  ? "Enter your Remote server address or a chat link."
                  : login.methods.password
                    ? login.methods.google
                      ? "Administrators use their local password. Invited users sign in with Google."
                      : "Use the local administrator password set up on this Remote server."
                    : "Sign in with an invited account."}
            </Text>
          </View>

          {login.pending ? (
            <View className="gap-3">
              <Field label="Code">
                <TextInput
                  accessibilityLabel="Code"
                  autoComplete="one-time-code"
                  autoCapitalize="none"
                  style={[styles.input, { letterSpacing: 1.4 }]}
                  value={login.code}
                  onChangeText={login.setCode}
                  onSubmitEditing={login.verify}
                  autoFocus
                />
              </Field>
              <Button
                label="Verify"
                busy={login.submitting}
                onPress={login.verify}
              />
              <Pressable
                accessibilityRole="button"
                disabled={login.submitting}
                onPress={login.cancel}
                style={styles.button}
              >
                <Text style={styles.description}>Cancel and sign in again</Text>
              </Pressable>
            </View>
          ) : (
            <>
              <View className="gap-3">
                {!login.methods ? (
                  <Field label="Remote URL">
                    <TextInput
                      accessibilityLabel="Remote URL"
                      keyboardType="url"
                      autoComplete="off"
                      autoCapitalize="none"
                      autoCorrect={false}
                      editable={!login.submitting}
                      placeholder="https://remote.example.com"
                      placeholderTextColor={theme.subtle}
                      style={styles.input}
                      value={login.remoteUrl}
                      onChangeText={login.changeServer}
                      onSubmitEditing={
                        !login.methods ? login.connect : undefined
                      }
                    />
                  </Field>
                ) : null}
                {login.methods?.password && (
                  <>
                    <Field label="Admin email">
                      <TextInput
                        accessibilityLabel="Admin email"
                        autoComplete="username"
                        autoCapitalize="none"
                        keyboardType="email-address"
                        style={styles.input}
                        value={login.email}
                        onChangeText={login.setEmail}
                      />
                    </Field>
                    <Field label="Password">
                      <TextInput
                        accessibilityLabel="Password"
                        autoComplete="current-password"
                        secureTextEntry
                        style={styles.input}
                        value={login.password}
                        onChangeText={login.setPassword}
                        onSubmitEditing={login.signIn}
                      />
                    </Field>
                  </>
                )}
                {(!login.methods || login.methods.password) && (
                  <Button
                    label={
                      login.methods ? "Sign in as administrator" : "Continue"
                    }
                    busy={login.submitting}
                    onPress={login.methods ? login.signIn : login.connect}
                  />
                )}
              </View>

              {(login.methods?.google || login.methods?.apple) && (
                <>
                  {login.methods.password && (
                    <View className="flex-row items-center gap-3">
                      <View style={styles.line} />
                      <Text style={styles.dividerText}>invited users</Text>
                      <View style={styles.line} />
                    </View>
                  )}
                  {login.methods.google && (
                    <Pressable
                      accessibilityRole="link"
                      onPress={login.signInWithGoogle}
                      disabled={login.submitting}
                      style={[styles.button, styles.googleButton]}
                    >
                      <GoogleMark />
                      <Text style={styles.googleLabel}>
                        Sign in with Google
                      </Text>
                    </Pressable>
                  )}
                  {login.methods.apple &&
                    (login.appleURL ? (
                      <>
                        <Pressable
                          accessibilityRole="link"
                          onPress={() => {
                            const url = login.appleURL;
                            if (!url) return;
                            if (Platform.OS === "web")
                              window.open(url, "_blank", "noopener,noreferrer");
                            else void Linking.openURL(url);
                          }}
                          style={[styles.button, styles.googleButton]}
                        >
                          <Text style={styles.googleLabel}>
                            Open Apple sign-in
                          </Text>
                        </Pressable>
                        <Text style={styles.description}>
                          Enter code {login.appleCode} in your browser, then
                          return to Remote.
                        </Text>
                        <Pressable
                          accessibilityRole="button"
                          onPress={login.cancelApple}
                          style={styles.button}
                        >
                          <Text style={styles.description}>
                            Cancel Apple sign-in
                          </Text>
                        </Pressable>
                      </>
                    ) : (
                      <Pressable
                        accessibilityRole="button"
                        onPress={login.signInWithApple}
                        disabled={login.submitting}
                        style={[styles.button, styles.appleButton]}
                      >
                        <AppleMark />
                        <Text style={styles.buttonLabel}>
                          Sign in with Apple
                        </Text>
                      </Pressable>
                    ))}
                </>
              )}
            </>
          )}
          {login.methods && !login.pending && (
            <Pressable
              disabled={login.submitting}
              accessibilityRole="button"
              onPress={() => login.changeServer(login.remoteUrl)}
            >
              <Text style={styles.description}>Change server</Text>
            </Pressable>
          )}
          {login.error && (
            <Text accessibilityRole="alert" style={styles.error}>
              {login.error}
            </Text>
          )}
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

function Field({ label, children }: PropsWithChildren<{ label: string }>) {
  return (
    <View className="gap-1.5">
      <Text style={styles.label}>{label}</Text>
      {children}
    </View>
  );
}

function Button({
  label,
  busy,
  onPress,
}: {
  label: string;
  busy: boolean;
  onPress: () => void;
}) {
  return (
    <Pressable
      accessibilityRole="button"
      disabled={busy}
      onPress={onPress}
      style={({ pressed }) => [
        styles.button,
        styles.primary,
        (pressed || busy) && styles.dim,
      ]}
    >
      {busy && <ActivityIndicator size="small" color={theme.onAccent} />}
      <Text style={styles.buttonLabel}>{label}</Text>
    </Pressable>
  );
}

function AppleMark() {
  return (
    <Svg viewBox="0 0 24 24" width={17} height={17} accessible={false}>
      <Path
        fill="#fff"
        d="M17.1 12.5c0-2 1.6-3 1.7-3.1-1-1.6-2.7-1.8-3.3-1.8-1.4-.2-2.7.8-3.4.8-.7 0-1.8-.8-3-.8C6.6 7.7 5 9.8 5 12.4c0 3.8 2.7 7.6 4.2 7.6.7 0 1.3-.5 2.9-.5 1.5 0 1.9.5 2.8.5 1.6 0 3.4-2.8 4-4.1-.1 0-1.8-1-1.8-3.4ZM14.6 6.2c.7-.8 1.1-1.7 1-2.7-.9.1-1.9.6-2.6 1.4-.6.7-1.1 1.7-1 2.6 1 .1 2-.5 2.6-1.3Z"
      />
    </Svg>
  );
}

function GoogleMark() {
  return (
    <Svg viewBox="0 0 48 48" width={16} height={16} accessible={false}>
      <Path
        fill="#FFC107"
        d="M43.6 20.5H42V20H24v8h11.3c-1.6 4.7-6.1 8-11.3 8-6.6 0-12-5.4-12-12s5.4-12 12-12c3.1 0 5.9 1.2 8 3l5.7-5.7C33.8 6.2 29.1 4 24 4 13 4 4 13 4 24s9 20 20 20 20-9 20-20c0-1.3-.1-2.4-.4-3.5z"
      />
      <Path
        fill="#FF3D00"
        d="M6.3 14.7l6.6 4.8C14.6 16 19 13 24 13c3.1 0 5.9 1.2 8 3l5.7-5.7C33.8 6.2 29.1 4 24 4 16.3 4 9.6 8.4 6.3 14.7z"
      />
      <Path
        fill="#4CAF50"
        d="M24 44c5 0 9.6-1.9 13.1-5l-6-5c-2 1.5-4.5 2.4-7.1 2.4-5.2 0-9.6-3.3-11.3-8l-6.5 5C9.5 39.6 16.2 44 24 44z"
      />
      <Path
        fill="#1976D2"
        d="M43.6 20.5H42V20H24v8h11.3c-.8 2.3-2.2 4.3-4.2 5.7l6 5c-.4.4 6.4-4.7 6.4-14.7 0-1.3-.1-2.4-.4-3.5z"
      />
    </Svg>
  );
}

const styles = StyleSheet.create({
  shell: { flex: 1, backgroundColor: theme.app },
  center: {
    flexGrow: 1,
    justifyContent: "center",
    alignItems: "center",
    padding: 20,
  },
  title: {
    color: theme.bright,
    fontSize: 24,
    lineHeight: 32,
    fontFamily: "Geist_600SemiBold",
    letterSpacing: -0.6,
    textAlign: "center",
  },
  description: {
    fontFamily: "Geist_400Regular",
    color: theme.muted,
    fontSize: 14,
    lineHeight: 23,
    textAlign: "center",
  },
  label: {
    fontFamily: "Geist_400Regular",
    color: theme.muted,
    fontSize: 12,
    lineHeight: 16,
  },
  input: {
    fontFamily: "Geist_400Regular",
    height: 44,
    borderRadius: 6,
    backgroundColor: theme.surface,
    borderWidth: 1,
    borderColor: theme.line,
    color: theme.bright,
    paddingHorizontal: 12,
    fontSize: 14,
  },
  button: {
    minHeight: 44,
    borderRadius: 6,
    flexDirection: "row",
    justifyContent: "center",
    alignItems: "center",
    paddingHorizontal: 16,
    gap: 8,
  },
  primary: { backgroundColor: theme.accent },
  dim: { opacity: 0.6 },
  buttonLabel: {
    color: theme.onAccent,
    fontSize: 14,
    fontFamily: "Geist_500Medium",
  },
  dividerText: {
    fontFamily: "Geist_400Regular",
    color: theme.subtle,
    fontSize: 11,
  },
  line: { height: 1, flex: 1, backgroundColor: theme.tint },
  appleButton: {
    backgroundColor: "#000",
    borderWidth: 1,
    borderColor: "#71747b",
  },
  googleButton: { backgroundColor: "#fff", gap: 10 },
  googleLabel: {
    color: "#20242a",
    fontSize: 14,
    fontFamily: "Geist_500Medium",
  },
  error: {
    fontFamily: "Geist_400Regular",
    color: theme.error,
    backgroundColor: theme.errorSurface,
    borderRadius: 8,
    padding: 12,
    fontSize: 12,
    lineHeight: 19,
  },
});
