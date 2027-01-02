import { useState } from "react";
import { Linking, ScrollView } from "react-native";
import * as Clipboard from "expo-clipboard";
import type {
  AppApplication,
  AppCredentials,
  AppInstance,
  AppInstanceStatus,
} from "@/modules/applications/models/application.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot.tsx";
import { AppIcon } from "@/modules/applications/ui/mobile/AppIcon.tsx";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { IconButton } from "@/core/ui/mobile/IconButton.tsx";

export function InstalledRow({
  instance,
  application,
  controller,
}: {
  instance: AppInstance;
  /** Catalog entry, if the catalog has loaded; drives the icon and layout. */
  application?: AppApplication;
  controller: ApplicationsController;
}) {
  const {
    hasContainer,
    hasPortBinding,
    hasAssignedConnection,
    hasFutrxApp,
    instanceProblem,
    instanceLifecycleAction,
    pendingUpgradeVersion,
    uninstallConsequence,
    instanceSummary,
  } = useApplicationPresentation();

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [editingPort, setEditingPort] = useState(false);
  const [portDraft, setPortDraft] = useState(String(instance.externalPort));
  const confirm = useConfirm();

  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    setErr(null);
    try {
      await action();
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const savePort = () =>
    run(async () => {
      const port = Number(portDraft.trim());
      if (!Number.isInteger(port) || port < 1 || port > 65535) {
        throw new Error("Port must be 1–65535.");
      }
      await controller.setPort(instance.id, port);
      setEditingPort(false);
    });

  const running = instance.status === "running";
  const applicationHasContainer = hasContainer(application);
  const applicationHasPort = hasPortBinding(application);
  const connectionAssigned = hasAssignedConnection(instance, application);
  const lifecycleAction = instanceLifecycleAction(instance.status);
  const pendingUpgrade = pendingUpgradeVersion(instance, application);
  const problem = instanceProblem(instance);
  const stop = () => void run(() => controller.stop(instance.id));
  const { launchUrl } = instance;

  const remove = async () => {
    await confirm({
      title: `Uninstall ${instance.name}?`,
      description: applicationHasContainer
        ? "This cannot be undone."
        : undefined,
      message: uninstallConsequence(instance, application),
      confirmLabel: "Uninstall",
      pendingLabel: "Uninstalling…",
      tone: "danger",
      action: () => controller.uninstall(instance.id),
    });
  };

  const publicEnv = instance.envPublic
    ? Object.entries(instance.envPublic).map(([key, value]) => (
        <Span key={key} className="font-mono text-ink-400">
          · {key}=<Span className="text-ink-200">{value}</Span>
        </Span>
      ))
    : null;

  return (
    <Div className="space-y-1.5 rounded-md border border-line bg-tint px-3 py-2.5">
      <Div className="flex min-w-0 flex-wrap items-center gap-2">
        <Div className="flex-none text-ink-300">
          <AppIcon
            application={
              application ?? { id: instance.applicationId, name: instance.name }
            }
            className="h-4 w-4"
          />
        </Div>
        <Span className="text-[13px] font-medium text-ink-50">
          {instance.name}
        </Span>
        <Span className="font-mono text-[11px] text-ink-400">
          {instance.applicationId}
        </Span>
        <StatusBadge status={instance.status} />
        {!!pendingUpgrade && (
          <Span className="rounded border border-accent-yellow/30 px-1.5 py-0.5 text-[10.5px] text-accent-yellow">
            {pendingUpgrade} on start
          </Span>
        )}
        <Div className="ml-auto flex flex-wrap items-center gap-1">
          {!!launchUrl && (
            <Button
              onClick={() => void run(() => Linking.openURL(launchUrl))}
              className="h-7 flex-row items-center gap-1.5 rounded-md border border-accent-blue/40 px-2.5"
            >
              <Ico
                name="ExternalLink"
                className="h-3.5 w-3.5 text-accent-blue"
              />
              <Span className="text-[12px] font-medium text-accent-blue">
                Open app
              </Span>
            </Button>
          )}
          <ExtensionSlot
            name={EXTENSION_SLOTS.applicationCardActions}
            scope={controller.scope}
            projectId={instance.projectId}
            instance={instance}
          />
          {lifecycleAction === "stop" ? (
            <IconButton
              label="Stop"
              title="Stop"
              onClick={stop}
              disabled={busy}
            >
              <Ico name="Square" className="h-3.5 w-3.5" />
            </IconButton>
          ) : lifecycleAction === "start" ? (
            <IconButton
              label="Start"
              title="Start"
              onClick={() => void run(() => controller.start(instance.id))}
              disabled={busy}
            >
              <Ico name="Play" className="h-3.5 w-3.5" />
            </IconButton>
          ) : null}
          <IconButton
            label="Uninstall"
            title="Uninstall"
            onClick={() => void remove()}
            disabled={busy}
            tone="danger"
          >
            <Ico name="Trash" className="h-3.5 w-3.5" />
          </IconButton>
        </Div>
      </Div>

      {connectionAssigned ? (
        <Div className="flex flex-wrap items-center gap-2">
          <Span className="text-[12px] text-ink-400">host</Span>
          {editingPort ? (
            <Div className="inline-flex items-center gap-1">
              <Input
                value={portDraft}
                keyboardType="number-pad"
                onChangeText={setPortDraft}
                className="h-7 w-20 rounded border border-line bg-inset px-2 font-mono text-[12px] text-ink-50"
              />
              <IconButton
                label="Save port"
                title="Save port"
                onClick={savePort}
                disabled={busy}
              >
                <Ico name="Check" className="h-3.5 w-3.5" />
              </IconButton>
              <IconButton
                label="Cancel"
                title="Cancel"
                onClick={() => {
                  setEditingPort(false);
                  setPortDraft(String(instance.externalPort));
                }}
                disabled={busy}
              >
                <Ico name="X" className="h-3.5 w-3.5" />
              </IconButton>
            </Div>
          ) : (
            <Button
              onClick={() => setEditingPort(true)}
              label="Change host port"
              className="font-mono text-[12px] text-ink-100 underline"
            >
              {instance.bindAddress}:{instance.externalPort}
            </Button>
          )}
          <Span className="text-[12px] text-ink-400">→ container</Span>
          <Span className="font-mono text-[12px] text-ink-100">
            {instance.internalPort}
          </Span>
          {publicEnv}
        </Div>
      ) : applicationHasPort ? (
        <Span className="text-[12px] text-ink-400">
          Connection details were not assigned before this attempt failed.
        </Span>
      ) : (
        <Div className="flex flex-wrap items-center gap-2">
          <Span className="text-[12px] text-ink-400">
            {instanceSummary(application, running)}
          </Span>
          {publicEnv}
        </Div>
      )}

      {connectionAssigned && (
        <ConnectionDetails instance={instance} controller={controller} />
      )}

      {hasFutrxApp(instance) && (
        <AppLog instance={instance} controller={controller} />
      )}

      {!!instance.error && !!problem && (
        <InstanceError
          summary={problem.message}
          message={instance.error}
          onRetryStop={problem.retryStop ? stop : undefined}
          busy={busy}
        />
      )}
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}

function InstanceError({
  summary,
  message,
  onRetryStop,
  busy,
}: {
  summary: string;
  message: string;
  onRetryStop?: () => void;
  busy: boolean;
}) {
  const [open, setOpen] = useState(false);
  return (
    <Div
      accessibilityRole="alert"
      className="rounded-md border border-accent-red/25 bg-accent-red/[0.06] px-2.5 py-2"
    >
      <Span className="text-[11.5px] text-accent-red">{summary}</Span>
      {!!onRetryStop && (
        <Button
          onClick={onRetryStop}
          disabled={busy}
          className="mt-1.5 h-7 self-start rounded-md border border-accent-red/40 px-2.5"
        >
          <Span className="text-[12px] font-medium text-accent-red">
            {busy ? "Stopping…" : "Retry stop"}
          </Span>
        </Button>
      )}
      <Button
        onClick={() => setOpen((current) => !current)}
        accessibilityState={{ expanded: open }}
        className="mt-1.5 self-start text-[11.5px] text-ink-300"
      >
        Technical details
      </Button>
      {open && (
        <ScrollView
          className="mt-1.5 max-h-48 rounded bg-inset p-2"
          nestedScrollEnabled
        >
          <Span className="font-mono text-[11px] text-accent-red">
            {message}
          </Span>
        </ScrollView>
      )}
    </Div>
  );
}

// AppLog shows the newest log lines of a FutrX app's server on demand.
function AppLog({
  instance,
  controller,
}: {
  instance: AppInstance;
  controller: ApplicationsController;
}) {
  const [logs, setLogs] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const load = async () => {
    setLoading(true);
    setErr(null);
    try {
      setLogs(await controller.logs(instance.id));
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setLoading(false);
    }
  };

  return (
    <Div className="space-y-1.5">
      <Button
        onClick={() => (logs === null ? void load() : setLogs(null))}
        disabled={loading}
        className="inline-flex items-center gap-1 text-[11.5px] text-ink-300"
      >
        <Ico name="FileText" className="h-3.5 w-3.5" />
        <Span>
          {loading
            ? "Loading log…"
            : logs === null
              ? "App log"
              : "Hide app log"}
        </Span>
      </Button>
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
      {logs !== null && (
        <ScrollView
          className="max-h-64 rounded-md border border-line bg-inset p-2.5"
          nestedScrollEnabled
        >
          <Span className="font-mono text-[11px] text-ink-200">
            {logs.trim() || "The log is empty."}
          </Span>
        </ScrollView>
      )}
    </Div>
  );
}

// ConnectionDetails shows how to reach an installed app and, on demand, its
// (otherwise redacted) credentials fetched from the authorized endpoint.
function ConnectionDetails({
  instance,
  controller,
}: {
  instance: AppInstance;
  controller: ApplicationsController;
}) {
  const [open, setOpen] = useState(false);
  const [credentials, setCredentials] = useState<AppCredentials | null>(null);
  const [loading, setLoading] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const toggle = async () => {
    if (open) {
      setOpen(false);
      return;
    }
    setOpen(true);
    if (credentials) return;
    setLoading(true);
    setErr(null);
    try {
      setCredentials(await controller.credentials(instance.id));
    } catch (error) {
      setErr((error as Error).message);
    } finally {
      setLoading(false);
    }
  };

  const fromContainers = `${instance.containerName}.lxd:${instance.internalPort}`;
  const fromHost = `${instance.bindAddress}:${instance.externalPort}`;

  return (
    <Div className="space-y-1.5">
      <Button
        onClick={toggle}
        className="inline-flex items-center gap-1 text-[11.5px] text-ink-300"
      >
        <Ico name="Eye" className="h-3.5 w-3.5" />
        <Span>{open ? "Hide connection" : "Connection & credentials"}</Span>
      </Button>

      {open && (
        <Div className="space-y-1.5 rounded-md border border-line bg-inset p-2.5">
          <CopyLine label="Host (containers)" value={fromContainers} />
          <CopyLine label="Host (host)" value={fromHost} />
          <CopyLine
            label="Port (internal)"
            value={String(instance.internalPort)}
          />
          <CopyLine label="Port (host)" value={String(instance.externalPort)} />

          {loading && (
            <Span className="text-[12px] text-ink-400">
              Loading credentials…
            </Span>
          )}
          {!!err && <Span className="text-[12px] text-accent-red">{err}</Span>}

          {credentials && (
            <>
              {!!credentials.username && (
                <CopyLine label="User" value={credentials.username} />
              )}
              {!!credentials.password && (
                <SecretLine label="Password" value={credentials.password} />
              )}
              {!!credentials.database && (
                <CopyLine label="Database" value={credentials.database} />
              )}
              {!credentials.username &&
                !credentials.password &&
                !credentials.database && (
                  <Span className="text-[12px] text-ink-400">
                    No credentials required.
                  </Span>
                )}
            </>
          )}
        </Div>
      )}
    </Div>
  );
}

function CopyLine({ label, value }: { label: string; value: string }) {
  return (
    <Div className="flex items-center gap-2">
      <Span className="w-28 text-[12px] text-ink-400">{label}</Span>
      <Span className="min-w-0 flex-1 font-mono text-[12px] text-ink-100">
        {value}
      </Span>
      <Button
        onClick={() => void Clipboard.setStringAsync(value)}
        className="text-[11px] text-ink-300"
      >
        copy
      </Button>
    </Div>
  );
}

function SecretLine({ label, value }: { label: string; value: string }) {
  const [shown, setShown] = useState(false);
  return (
    <Div className="flex items-center gap-2">
      <Span className="w-28 text-[12px] text-ink-400">{label}</Span>
      <Span className="min-w-0 flex-1 font-mono text-[12px] text-ink-100">
        {shown ? value : "•".repeat(Math.min(16, value.length || 8))}
      </Span>
      <Button
        onClick={() => setShown((current) => !current)}
        className="text-[11px] text-ink-300"
      >
        {shown ? "hide" : "show"}
      </Button>
      <Button
        onClick={() => void Clipboard.setStringAsync(value)}
        className="text-[11px] text-ink-300"
      >
        copy
      </Button>
    </Div>
  );
}

function StatusBadge({ status }: { status: AppInstanceStatus }) {
  const styles: Record<AppInstanceStatus, string> = {
    running: "text-accent-green border-accent-green/30 bg-accent-green/[0.08]",
    stopped: "text-ink-300 border-line bg-tint",
    installing: "text-accent-blue border-accent-blue/30 bg-accent-blue/[0.08]",
    error: "text-accent-red border-accent-red/30 bg-accent-red/[0.08]",
  };
  return (
    <Span
      className={`rounded border px-1.5 py-0.5 text-[10.5px] ${styles[status]}`}
    >
      {status}
    </Span>
  );
}
