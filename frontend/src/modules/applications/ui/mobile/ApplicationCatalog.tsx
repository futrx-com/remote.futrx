import { useState } from "react";
import {
  KeyboardAvoidingView,
  Modal as NativeModal,
  Platform,
  Pressable,
  ScrollView,
} from "react-native";
import type {
  AppApplication,
  AppInstallRun,
} from "@/modules/applications/models/application.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { useApplicationInstallForm } from "@/modules/applications/hooks/useApplicationInstallForm.ts";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { ApplicationPermissions } from "@/modules/applications/ui/mobile/ApplicationPermissions.tsx";
import { ApplicationInstallRunCard } from "@/modules/applications/ui/mobile/ApplicationInstallRunCard.tsx";
import { CloseButton } from "@/core/ui/mobile/CloseButton.tsx";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { palette } from "@/styles/theme";
import { themeVars } from "@/styles/themeVars";

export function InstallControl({
  application,
  installed,
  failed,
  run,
  controller,
}: {
  application: AppApplication;
  installed: boolean;
  failed: boolean;
  run?: AppInstallRun;
  controller: ApplicationsController;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      {run?.state === "running" || (installed && run?.state === "succeeded") ? (
        <Button
          onClick={() => setOpen(true)}
          className="inline-flex h-8 flex-none items-center gap-1 rounded border border-line px-2.5 text-[12px] font-medium text-ink-200"
        >
          <Ico
            name={run.state === "running" ? "Loader" : "Check"}
            className="h-3.5 w-3.5"
          />
          <Span>{run.state === "running" ? "View progress" : "View log"}</Span>
        </Button>
      ) : installed ? null : (
        <Button
          onClick={() => setOpen(true)}
          disabled={controller.loading || Boolean(controller.error)}
          className="inline-flex h-8 flex-none items-center gap-1 rounded bg-accent-blue/80 px-2.5 text-[12px] font-medium text-on-accent"
        >
          <Ico
            name={failed || run?.state === "failed" ? "RotateCcw" : "Plus"}
            className="h-3.5 w-3.5"
          />
          <Span>
            {failed || run?.state === "failed"
              ? "Retry"
              : controller.scope === "global"
                ? "Install globally"
                : "Install in project"}
          </Span>
        </Button>
      )}
      {open && (
        <InstallDialog
          application={application}
          installed={installed}
          controller={controller}
          onClose={() => setOpen(false)}
        />
      )}
    </>
  );
}

function InstallDialog({
  application,
  onClose,
  controller,
  installed,
}: {
  application: AppApplication;
  onClose: () => void;
  controller: ApplicationsController;
  installed: boolean;
}) {
  const theme = useTheme();
  const { hasPortBinding } = useApplicationPresentation();

  const asksForPort = hasPortBinding(application);
  const {
    name,
    setName,
    env,
    setEnv,
    externalPort,
    setExternalPort,
    busy: submitting,
    err,
    requested,
    submit,
  } = useApplicationInstallForm(application, asksForPort, controller.install);
  const latest = controller.installRuns.find(
    (run) => run.applicationId === application.id,
  );
  const run =
    latest?.state === "succeeded" && !installed && !requested
      ? undefined
      : latest;
  const busy = submitting || run?.state === "running";
  const succeeded = run?.state === "succeeded";
  const wide = application.env?.some((variable) => variable.format === "json");

  return (
    <NativeModal
      visible
      transparent
      animationType="fade"
      onRequestClose={onClose}
    >
      <KeyboardAvoidingView
        behavior={Platform.OS === "ios" ? "padding" : undefined}
        style={[
          { flex: 1 },
          themeVars[theme === palette.dark ? "dark" : "light"],
        ]}
        className="items-center justify-center bg-black/60 p-4"
      >
        <Pressable className="absolute inset-0" onPress={onClose} />
        <Div
          className="max-h-full w-full min-w-0 flex-col overflow-hidden rounded-lg border border-line bg-surface shadow-xl"
          style={{ maxWidth: wide ? 672 : 448 }}
        >
          <Div className="flex flex-none items-center gap-2 px-4 pb-3 pt-4">
            <Ico name="Server" className="h-4 w-4 text-ink-200" />
            <Span
              accessibilityRole="header"
              className="text-[14px] font-semibold text-ink-50"
            >
              Install {application.name}
            </Span>
            <CloseButton onClick={onClose} className="ml-auto" />
          </Div>

          <ScrollView
            className="min-h-0 flex-shrink"
            contentContainerStyle={{
              gap: 12,
              paddingHorizontal: 16,
              paddingBottom: 12,
            }}
            keyboardShouldPersistTaps="handled"
          >
            {!busy && !succeeded && (
              <Div
                className="space-y-3"
                pointerEvents={submitting ? "none" : "auto"}
              >
                <Div className="space-y-1">
                  <Span className="text-[11.5px] text-ink-300">
                    Display name
                  </Span>
                  <Input
                    value={name}
                    onChangeText={setName}
                    className="h-9 w-full rounded border border-line bg-inset px-2.5 text-[13px] text-ink-50"
                  />
                </Div>

                {(application.env ?? []).map((variable) => (
                  <Div key={variable.key} className="space-y-1">
                    <Span className="text-[11.5px] text-ink-300">
                      {variable.label || variable.key}
                      {variable.required ? " *" : ""}
                      {variable.generate === "password"
                        ? " — leave blank to auto-generate"
                        : ""}
                    </Span>
                    {variable.format === "json" ? (
                      <>
                        <Input
                          value={env[variable.key] ?? variable.default ?? ""}
                          multiline
                          numberOfLines={16}
                          spellCheck={false}
                          autoCapitalize="none"
                          autoCorrect={false}
                          textAlignVertical="top"
                          onChangeText={(text) =>
                            setEnv((current) => ({
                              ...current,
                              [variable.key]: text,
                            }))
                          }
                          className="min-h-48 w-full rounded border border-line bg-inset px-2.5 py-2 font-mono text-[12px] leading-relaxed text-ink-50"
                        />
                        <Span className="text-[11px] text-ink-400">
                          Edit the complete JSON object before installing.
                          {variable.secret
                            ? " The saved value is hidden from installed app details."
                            : ""}
                        </Span>
                      </>
                    ) : (
                      <Input
                        secureTextEntry={!!variable.secret}
                        value={env[variable.key] ?? ""}
                        placeholder={
                          variable.default ? `default: ${variable.default}` : ""
                        }
                        autoComplete="off"
                        autoCapitalize="none"
                        autoCorrect={false}
                        spellCheck={false}
                        onChangeText={(text) =>
                          setEnv((current) => ({
                            ...current,
                            [variable.key]: text,
                          }))
                        }
                        className="h-9 w-full rounded border border-line bg-inset px-2.5 font-mono text-[13px] text-ink-50"
                      />
                    )}
                  </Div>
                ))}

                {asksForPort && (
                  <Div className="space-y-1">
                    <Span className="text-[11.5px] text-ink-300">
                      Host port — blank auto-picks a free one (internal{" "}
                      {application.port.internal})
                    </Span>
                    <Input
                      value={externalPort}
                      keyboardType="number-pad"
                      placeholder={String(
                        application.port.defaultExternal ||
                          application.port.internal,
                      )}
                      onChangeText={setExternalPort}
                      className="h-9 w-full rounded border border-line bg-inset px-2.5 font-mono text-[13px] text-ink-50"
                    />
                  </Div>
                )}
              </Div>
            )}
            {!busy && !succeeded && (
              <ApplicationPermissions application={application} />
            )}
            {run && <ApplicationInstallRunCard run={run} />}
            {run?.state === "running" && !!controller.error && (
              <Div className="flex-row flex-wrap items-center">
                <Span className="text-[12px] text-accent-yellow">
                  Could not refresh installation progress. The server may still
                  be installing.
                </Span>
                <Button
                  onClick={() => void controller.reload()}
                  className="ml-1 text-[12px] text-accent-yellow underline"
                >
                  Reconnect
                </Button>
              </Div>
            )}
          </ScrollView>

          <Div className="flex-none space-y-2 border-t border-line px-4 pb-4 pt-3">
            {busy && (
              <Span className="text-[12px] text-ink-300">
                You can close this dialog and return using View progress.
              </Span>
            )}
            {!!err && (
              <ScrollView
                className="max-h-24 rounded border border-accent-red/25 bg-accent-red/[0.06] px-2 py-1.5"
                nestedScrollEnabled
                ref={(node) => node?.scrollToEnd({ animated: false })}
              >
                <Span className="font-mono text-[11.5px] leading-relaxed text-accent-red">
                  {err}
                </Span>
              </ScrollView>
            )}

            <Div className="flex justify-end gap-2">
              <Button
                onClick={onClose}
                className="h-9 items-center justify-center rounded px-3 text-[13px] text-ink-300"
              >
                {busy || succeeded ? "Close" : "Cancel"}
              </Button>
              {!succeeded && (
                <Button
                  disabled={busy}
                  onClick={() => void submit()}
                  className="inline-flex h-9 items-center gap-1.5 rounded bg-accent-blue/80 px-3.5 text-[13px] font-medium text-on-accent"
                >
                  {busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
                  {!busy && run?.state === "failed" && (
                    <Ico name="RotateCcw" className="h-3.5 w-3.5" />
                  )}
                  <Span>
                    {busy
                      ? "Installing…"
                      : run?.state === "failed"
                        ? "Retry install"
                        : "Install"}
                  </Span>
                </Button>
              )}
            </Div>
          </Div>
        </Div>
      </KeyboardAvoidingView>
    </NativeModal>
  );
}
