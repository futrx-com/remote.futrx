import { useState } from "react";
import { Button, Div, Ico, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { useApplicationInstallForm } from "@/modules/applications/hooks/useApplicationInstallForm";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation";
import {
  useGlobalApplications,
  type ApplicationsController,
} from "@/modules/applications/hooks/useApplications";
import { useMarketplaceActions } from "@/modules/applications/hooks/useMarketplaceActions";
import type {
  AppApplication,
  AppInstance,
} from "@/modules/applications/models/application";

const action =
  "flex min-h-9 items-center gap-2 rounded-md border border-line px-2.5 text-xs text-ink-100";
const input =
  "min-h-10 rounded-md border border-line-strong bg-inset text-sm text-ink-100";

export function ApplicationsSettings({
  admin,
  onSettled,
}: {
  admin: boolean;
  onSettled: () => void;
}) {
  const controller = useGlobalApplications({
    enabled: admin,
    managesPackages: admin,
    onApplicationsSettled: onSettled,
  });
  const actions = useMarketplaceActions(controller);
  const { applicationDirectory } = useApplicationPresentation();
  const [installed, setInstalled] = useState(true);
  const [expanded, setExpanded] = useState<string>();
  if (!admin)
    return (
      <SettingsPanel
        title="Applications"
        icon="Server"
        description="Global applications are managed by server administrators."
      />
    );
  const entries = applicationDirectory(
    "global",
    controller.catalog,
    controller.instances,
    controller.packages,
    actions.marketplace?.apps ?? [],
  );
  const visible = entries.filter((entry) =>
    installed ? entry.installed : entry.listed,
  );
  return (
    <Div className="gap-3">
      <Div className="flex gap-1 self-start rounded-lg bg-tint p-1">
        {(["Installed", "Marketplace"] as const).map((label) => (
          <Button
            key={label}
            onClick={() => {
              setInstalled(label === "Installed");
              setExpanded(undefined);
            }}
            accessibilityState={{
              selected: installed === (label === "Installed"),
            }}
            className={`min-h-9 justify-center rounded-md px-3 text-[13px] font-medium ${installed === (label === "Installed") ? "bg-tint-strong text-ink-50" : "text-ink-300"}`}
          >
            {label}
          </Button>
        ))}
      </Div>
      {[controller.error, controller.packagesError, actions.marketplace?.error]
        .filter(Boolean)
        .map((info) => (
          <Div
            key={info}
            accessibilityRole="alert"
            className="text-xs text-accent-red"
          >
            {info}
          </Div>
        ))}
      {!!actions.feedback && (
        <Div accessibilityLiveRegion="polite" className="text-xs text-ink-300">
          {actions.feedback}
        </Div>
      )}
      {visible.map((entry) => {
        const run = controller.installRuns.find(
          (item) => item.applicationId === entry.id,
        );
        const release = entry.release;
        return (
          <SettingsPanel
            key={entry.id}
            title={entry.name}
            icon="InstallPackage"
            description={[
              entry.version,
              entry.application?.description || release?.description,
            ]
              .filter(Boolean)
              .join(" · ")}
            actions={
              <Button
                className={action}
                label={`Details for ${entry.name}`}
                accessibilityState={{ expanded: expanded === entry.id }}
                onClick={() =>
                  setExpanded(expanded === entry.id ? undefined : entry.id)
                }
              >
                <Ico
                  name={expanded === entry.id ? "ChevronDown" : "ChevronRight"}
                  className="h-3.5 w-3.5"
                />
              </Button>
            }
          >
            {expanded === entry.id && (
              <Div className="gap-3 p-3">
                {!!entry.pkg?.error && (
                  <Span className="text-xs text-accent-red">
                    {entry.pkg.error}
                  </Span>
                )}
                {!!run && (
                  <Span className="text-xs text-ink-300">{`Installation · ${run.state}`}</Span>
                )}
                {release && (release.available || release.update) && (
                  <Button
                    className={`${action} self-start`}
                    disabled={!!actions.busy}
                    onClick={() => void actions.apply(release)}
                  >
                    {actions.busy === entry.id
                      ? "Applying…"
                      : release.update
                        ? "Update package"
                        : "Add to catalog"}
                  </Button>
                )}
                {entry.instances.map((instance) => (
                  <Instance
                    key={instance.id}
                    instance={instance}
                    controller={controller}
                  />
                ))}
                {entry.application?.scopes.includes("global") &&
                  !entry.instances.some(
                    (instance) => instance.status !== "error",
                  ) && (
                    <Install
                      key={entry.application.id}
                      application={entry.application}
                      controller={controller}
                    />
                  )}
              </Div>
            )}
          </SettingsPanel>
        );
      })}
      {!visible.length && (
        <Div className="rounded-card border border-dashed border-line px-4 py-8 text-center text-sm text-ink-300">
          {controller.loading ||
          controller.catalogLoading ||
          (!installed && actions.marketplace && !actions.marketplace.loaded)
            ? "Loading applications…"
            : installed
              ? "No apps installed on this server."
              : "No apps available."}
        </Div>
      )}
    </Div>
  );
}

function Install({
  application,
  controller,
}: {
  application: AppApplication;
  controller: ApplicationsController;
}) {
  const { hasPortBinding } = useApplicationPresentation();
  const asksForPort = hasPortBinding(application);
  const form = useApplicationInstallForm(
    application,
    asksForPort,
    controller.install,
  );
  return (
    <Div className="gap-2">
      <Span className="text-xs text-ink-300">Instance name</Span>
      <Input
        accessibilityLabel="Instance name"
        value={form.name}
        onChangeText={form.setName}
        className={input}
        style={{ paddingHorizontal: 10 }}
      />
      {application.env?.map((variable) => (
        <Div key={variable.key} className="gap-1">
          <Span className="text-xs text-ink-300">
            {variable.label || variable.key}
          </Span>
          <Input
            accessibilityLabel={variable.label || variable.key}
            secureTextEntry={variable.secret}
            value={form.env[variable.key] ?? ""}
            placeholder={variable.secret ? undefined : variable.default}
            onChangeText={(text) =>
              form.setEnv((current) => ({ ...current, [variable.key]: text }))
            }
            autoCapitalize="none"
            className={input}
            style={{ paddingHorizontal: 10 }}
          />
        </Div>
      ))}
      {asksForPort && (
        <Input
          accessibilityLabel="Host port"
          placeholder="Host port"
          keyboardType="number-pad"
          value={form.externalPort}
          onChangeText={form.setExternalPort}
          className={input}
          style={{ paddingHorizontal: 10 }}
        />
      )}
      {!!form.err && (
        <Div accessibilityRole="alert" className="text-xs text-accent-red">
          {form.err}
        </Div>
      )}
      <Button
        className={`${action} self-start bg-accent-blue text-on-accent`}
        disabled={form.busy || form.requested}
        onClick={() => void form.submit()}
      >
        {form.busy || form.requested ? "Installing…" : "Install"}
      </Button>
    </Div>
  );
}

function Instance({
  instance,
  controller,
}: {
  instance: AppInstance;
  controller: ApplicationsController;
}) {
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [error, setError] = useState("");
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
    <Div className="gap-2 rounded-md border border-line p-3">
      <Span className="text-[13px] font-medium text-ink-100">
        {instance.name}
      </Span>
      <Span className="text-xs text-ink-400">
        {[
          instance.status,
          instance.applicationVersion,
          instance.externalPort ? `Port ${instance.externalPort}` : "",
        ]
          .filter(Boolean)
          .join(" · ")}
      </Span>
      {!!(error || instance.error) && (
        <Div accessibilityRole="alert" className="text-xs text-accent-red">
          {error || instance.error}
        </Div>
      )}
      <Div className="flex flex-wrap gap-2">
        {(instance.status === "running" || instance.status === "stopped") && (
          <Button
            className={action}
            disabled={busy}
            onClick={() =>
              void run(() =>
                instance.status === "running"
                  ? controller.stop(instance.id)
                  : controller.start(instance.id),
              )
            }
          >
            {instance.status === "running" ? "Stop" : "Start"}
          </Button>
        )}
        <Button
          className={`${action} text-accent-red`}
          disabled={busy || instance.status === "installing"}
          onClick={() => {
            if (!confirm) {
              setConfirm(true);
              return;
            }
            void run(() => controller.uninstall(instance.id));
          }}
        >
          {confirm ? "Confirm uninstall" : "Uninstall"}
        </Button>
        {confirm && (
          <Button className={action} onClick={() => setConfirm(false)}>
            Cancel
          </Button>
        )}
      </Div>
    </Div>
  );
}
