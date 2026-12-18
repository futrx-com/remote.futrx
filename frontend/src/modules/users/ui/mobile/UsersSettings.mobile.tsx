import { useState } from "react";
import { Linking, Text } from "react-native";
import { Button, Div, Ico, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { useGoogleOAuthSettingsController } from "@/modules/auth/hooks/useGoogleOAuthSettingsController";
import { usePermissionAdministration } from "@/modules/permissions/hooks/usePermissionAdministration";
import { PLATFORM_SCOPE } from "@/modules/users/constants/user-roles";
import { useRoleChoice } from "@/modules/users/hooks/useRoleChoice";
import { useUserDirectory } from "@/modules/users/hooks/useUserDirectory";

const field =
  "min-h-10 rounded-md border border-line-strong bg-inset text-sm text-ink-100";
const action =
  "flex min-h-9 items-center gap-2 rounded-md border border-line px-2.5 text-xs text-ink-100";

export function UsersSettings({
  origin,
  email,
  admin,
}: {
  origin: string;
  email: string;
  admin: boolean;
}) {
  if (!admin)
    return (
      <SettingsPanel
        title="Users"
        icon="Users"
        description="Users are admin-only. Ask your admin to add or remove people."
      />
    );
  return <Administration origin={origin} currentEmail={email} />;
}

function Administration({
  origin,
  currentEmail,
}: {
  origin: string;
  currentEmail: string;
}) {
  const google = useGoogleOAuthSettingsController();
  const directory = useUserDirectory(true);
  const permissions = usePermissionAdministration(true);
  const { boundCustomRoles } = useRoleChoice();
  const [email, setEmail] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [roleTarget, setRoleTarget] = useState<string>();
  const [removeTarget, setRemoveTarget] = useState<string>();
  const [newAdmin, setNewAdmin] = useState(false);
  async function run(operation: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await operation();
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason));
    } finally {
      setBusy(false);
    }
  }

  return (
    <Div className="gap-4">
      <SettingsPanel
        title="Google sign-in for users"
        icon="ShieldCheck"
        description="Administrators use the local password. Invited users use these Google OAuth credentials."
      >
        <Div className="gap-3 p-3">
          <Div className="gap-2 rounded-md border border-line bg-tint p-2.5">
            <Span className="text-xs text-ink-300">
              Create an OAuth 2.0 Web application in Google Cloud and add this
              authorized redirect URI.
            </Span>
            <Text
              selectable
              className="rounded border border-line bg-inset px-2.5 py-2 font-mono text-[11.5px] text-ink-100"
            >
              {google.settings?.redirectUrl || `${origin}/auth/google/callback`}
            </Text>
            <Button
              className="self-start text-xs text-accent-blue"
              onClick={() =>
                void run(() =>
                  Linking.openURL(
                    "https://console.cloud.google.com/apis/credentials",
                  ),
                )
              }
            >
              Open Google Cloud credentials
            </Button>
          </Div>
          <Span className="text-xs text-ink-300">Google client ID</Span>
          <Input
            accessibilityLabel="Google client ID"
            value={google.clientId}
            onChangeText={google.setClientId}
            autoCapitalize="none"
            autoCorrect={false}
            className={field}
            style={{ paddingHorizontal: 12 }}
          />
          <Span className="text-xs text-ink-300">Google client secret</Span>
          <Input
            accessibilityLabel="Google client secret"
            value={google.clientSecret}
            onChangeText={google.setClientSecret}
            placeholder={
              google.settings?.configured
                ? "Enter a new secret to replace the current one"
                : "Client secret"
            }
            secureTextEntry
            autoCapitalize="none"
            autoCorrect={false}
            className={field}
            style={{ paddingHorizontal: 12 }}
          />
          {!!google.error && (
            <Div accessibilityRole="alert" className="text-xs text-accent-red">
              {google.error}
            </Div>
          )}
          <Button
            disabled={google.loading || google.saving}
            onClick={() => void google.save()}
            className={`${action} self-start bg-accent-blue text-on-accent`}
          >
            {google.saving
              ? "Saving…"
              : google.settings?.configured
                ? "Update Google sign-in"
                : "Save Google sign-in"}
          </Button>
        </Div>
      </SettingsPanel>
      <SettingsPanel
        title="Users"
        icon="Users"
        description="Anyone listed here can sign in. Admins manage users and delete projects. Members can be added to specific projects."
      >
        <Div className="gap-3 p-3">
          {!!(error || directory.error || permissions.error) && (
            <Div
              accessibilityRole="alert"
              className="rounded-md border border-accent-red/30 p-2 text-xs text-accent-red"
            >
              {error || directory.error || permissions.error}
            </Div>
          )}
          {google.settings?.configured ? (
            <Div className="flex flex-wrap items-center gap-2">
              <Input
                value={email}
                onChangeText={setEmail}
                placeholder="Email address"
                accessibilityLabel="Email address"
                keyboardType="email-address"
                autoCapitalize="none"
                className={`${field} min-w-[160px] flex-1`}
                style={{ paddingHorizontal: 10 }}
              />
              <Button
                className={action}
                accessibilityState={{ selected: newAdmin }}
                onClick={() => setNewAdmin(!newAdmin)}
              >
                {newAdmin ? "Administrator" : "Member"}
              </Button>
              <Button
                className={`${action} bg-accent-blue text-on-accent`}
                disabled={busy || !email.trim()}
                onClick={() =>
                  void run(async () => {
                    const address = email.trim().toLowerCase();
                    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(address))
                      throw Error("That doesn't look like an email.");
                    await directory.add(address, newAdmin ? "admin" : "");
                    setEmail("");
                    setNewAdmin(false);
                  })
                }
              >
                Add user
              </Button>
            </Div>
          ) : (
            !google.loading && (
              <Div className="rounded-md border border-accent-yellow/25 bg-accent-yellow/[0.08] p-3 text-xs text-accent-yellow">
                Configure Google sign-in above before adding users.
              </Div>
            )
          )}
          {directory.loading && !directory.users && (
            <Span className="text-xs text-ink-400">Loading users…</Span>
          )}
          {directory.users?.map((user) => {
            const own = user.email.toLowerCase() === currentEmail.toLowerCase();
            const custom = boundCustomRoles(
              permissions.bindings,
              permissions.roles,
              user.email,
            );
            return (
              <Div
                key={user.email}
                className="gap-2 rounded-md border border-line px-3 py-2"
              >
                <Div className="flex items-center gap-2">
                  <Div className="min-w-0 flex-1">
                    <Span className="truncate text-[13px] text-ink-100">
                      {user.email}
                    </Span>
                    <Span className="text-xs text-ink-400">
                      {[
                        user.role === "admin" ? "Administrator" : "Member",
                        ...custom.map((role) => role.name),
                        own ? "You" : "",
                      ]
                        .filter(Boolean)
                        .join(" · ")}
                    </Span>
                  </Div>
                  {!own && (
                    <>
                      <Button
                        disabled={busy}
                        onClick={() =>
                          setRoleTarget(
                            roleTarget === user.email ? undefined : user.email,
                          )
                        }
                        className={action}
                      >
                        Change role
                      </Button>
                      <Button
                        disabled={busy}
                        label={`Remove ${user.email}`}
                        onClick={() => setRemoveTarget(user.email)}
                        className={`${action} text-accent-red`}
                      >
                        <Ico name="Trash" className="h-3.5 w-3.5" />
                      </Button>
                    </>
                  )}
                </Div>
                {roleTarget === user.email && !own && (
                  <Div className="flex flex-wrap gap-1">
                    {(["", "admin"] as const).map((role) => (
                      <Button
                        key={role}
                        className={action}
                        disabled={busy || user.role === role}
                        onClick={() =>
                          void run(() => directory.setRole(user.email, role))
                        }
                      >
                        {role ? "Administrator" : "Member"}
                      </Button>
                    ))}
                    {permissions.roles
                      .filter(({ id }) => id !== "admin" && id !== "member")
                      .map((role) => {
                        const bound = custom.some(({ id }) => id === role.id);
                        const target = {
                          roleId: role.id,
                          userEmail: user.email,
                          scope: PLATFORM_SCOPE,
                        };
                        return (
                          <Button
                            key={role.id}
                            className={action}
                            disabled={busy}
                            accessibilityState={{ selected: bound }}
                            onClick={() =>
                              void run(() =>
                                bound
                                  ? permissions.removeBinding(target)
                                  : permissions.addBinding(target),
                              )
                            }
                          >
                            {role.name}
                          </Button>
                        );
                      })}
                  </Div>
                )}
                {removeTarget === user.email && !own && (
                  <Div className="gap-2 rounded-md border border-accent-red/30 p-2">
                    <Span className="text-xs text-ink-300">{`${user.email} will no longer be able to sign in or reach shared projects.`}</Span>
                    <Div className="flex gap-2">
                      <Button
                        className={`${action} text-accent-red`}
                        disabled={busy}
                        onClick={() =>
                          void run(async () => {
                            await directory.remove(user.email);
                            setRemoveTarget(undefined);
                          })
                        }
                      >
                        Remove user
                      </Button>
                      <Button
                        className={action}
                        onClick={() => setRemoveTarget(undefined)}
                      >
                        Cancel
                      </Button>
                    </Div>
                  </Div>
                )}
              </Div>
            );
          })}
        </Div>
      </SettingsPanel>
    </Div>
  );
}
