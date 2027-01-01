import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useState } from "react";
import type {
  AppCredentials,
  AppApplication,
  AppInstance,
  AppInstanceStatus,
} from "@/modules/applications/models/application.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.tsx";
import {
  Check,
  ExternalLink,
  Eye,
  FileText,
  Play,
  Square,
  Trash,
  X,
} from "@/core/ui/web/icons.tsx";
import { AppIcon } from "@/modules/applications/ui/web/AppIcon.tsx";

import { IconButton } from "@/core/ui/web/IconButton.tsx";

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
  // Two different questions: infrastructure may exist without binding a host
  // port, in which case the row shows a summary instead of zeros.
  const applicationHasPort = hasPortBinding(application);
  const connectionAssigned = hasAssignedConnection(instance, application);
  const lifecycleAction = instanceLifecycleAction(instance.status);
  const pendingUpgrade = pendingUpgradeVersion(instance, application);
  const problem = instanceProblem(instance);
  const stop = () => void run(() => controller.stop(instance.id));

  const remove = async () => {
    // The dialog owns the request: a failure is shown inside it so the user can
    // retry or back out, instead of closing and leaving an error behind a row.
    await confirm({
      title: `Uninstall ${instance.name}?`,
      description: "This cannot be undone.",
      message: uninstallConsequence(instance, application),
      confirmLabel: "Uninstall",
      pendingLabel: "Uninstalling…",
      tone: "danger",
      action: () => controller.uninstall(instance.id),
    });
  };

  return (
    <div className="rounded-md border border-line bg-tint px-3 py-2.5 space-y-1.5">
      <div className="flex flex-wrap items-center gap-2 min-w-0">
        <span className="flex-none text-ink-300">
          <AppIcon
            application={
              application ?? { id: instance.applicationId, name: instance.name }
            }
            className="w-4 h-4"
          />
        </span>
        <span className="text-[13px] font-medium text-ink-50 truncate">
          {instance.name}
        </span>
        <span className="text-[11px] text-ink-400 font-mono">
          {instance.applicationId}
        </span>
        <StatusBadge status={instance.status} />
        {/* A stopped copy is the one place the installed version and the
            catalog's can drift: an upload upgrades what is running and leaves
            stopped apps for their owner to bring back up. */}
        {pendingUpgrade && (
          <span
            title={`Installed at ${instance.applicationVersion || "an unknown version"}. Starting it re-runs the install script at ${pendingUpgrade}.`}
            className="text-[10.5px] px-1.5 py-0.5 rounded border border-accent-yellow/30 text-accent-yellow whitespace-nowrap"
          >
            {pendingUpgrade} on start
          </span>
        )}
        <div className="ml-auto flex flex-wrap items-center gap-1">
          {instance.launchUrl && (
            <a
              href={instance.launchUrl}
              target="_blank"
              rel="noopener noreferrer"
              className="h-7 px-2.5 inline-flex items-center gap-1.5 rounded-md border border-accent-blue/40 text-[12px] font-medium text-accent-blue hover:bg-accent-blue/10"
            >
              <ExternalLink className="w-3.5 h-3.5" />
              Open app
            </a>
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
              <Square className="w-3.5 h-3.5" />
            </IconButton>
          ) : lifecycleAction === "start" ? (
            <IconButton
              label="Start"
              title="Start"
              onClick={() => void run(() => controller.start(instance.id))}
              disabled={busy}
            >
              <Play className="w-3.5 h-3.5" />
            </IconButton>
          ) : null}
          <IconButton
            label="Uninstall"
            title="Uninstall"
            onClick={() => void remove()}
            disabled={busy}
            tone="danger"
          >
            <Trash className="w-3.5 h-3.5" />
          </IconButton>
        </div>
      </div>

      {connectionAssigned ? (
        <div className="flex items-center gap-2 text-[12px] text-ink-300 flex-wrap">
          <span className="text-ink-400">host</span>
          {editingPort ? (
            <span className="inline-flex items-center gap-1">
              <input
                value={portDraft}
                inputMode="numeric"
                onInput={(event) =>
                  setPortDraft((event.target as HTMLInputElement).value)
                }
                className="h-7 w-20 px-2 rounded border border-line bg-inset text-[12px] font-mono text-ink-50 focus:outline-none focus:border-accent-blue/50"
              />
              <IconButton
                label="Save port"
                title="Save port"
                onClick={savePort}
                disabled={busy}
              >
                <Check className="w-3.5 h-3.5" />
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
                <X className="w-3.5 h-3.5" />
              </IconButton>
            </span>
          ) : (
            <button
              type="button"
              onClick={() => setEditingPort(true)}
              title="Change host port"
              className="font-mono text-ink-100 hover:text-accent-blue underline decoration-dotted underline-offset-2"
            >
              {instance.bindAddress}:{instance.externalPort}
            </button>
          )}
          <span className="text-ink-400">→ container</span>
          <span className="font-mono text-ink-100">
            {instance.internalPort}
          </span>
          {instance.envPublic &&
            Object.entries(instance.envPublic).map(([key, value]) => (
              <span key={key} className="text-ink-400 font-mono">
                · {key}=<span className="text-ink-200">{value}</span>
              </span>
            ))}
        </div>
      ) : applicationHasPort ? (
        <div className="text-[12px] text-ink-400">
          Connection details were not assigned before this attempt failed.
        </div>
      ) : (
        <div className="text-[12px] text-ink-400 flex items-center gap-2 flex-wrap">
          <span>{instanceSummary(application, running)}</span>
          {instance.envPublic &&
            Object.entries(instance.envPublic).map(([key, value]) => (
              <span key={key} className="font-mono">
                · {key}=<span className="text-ink-200">{value}</span>
              </span>
            ))}
        </div>
      )}

      {connectionAssigned && (
        <ConnectionDetails instance={instance} controller={controller} />
      )}

      {hasFutrxApp(instance) && (
        <AppLog instance={instance} controller={controller} />
      )}

      {instance.error && problem && (
        <InstanceError
          summary={problem.message}
          message={instance.error}
          onRetryStop={problem.retryStop ? stop : undefined}
          busy={busy}
        />
      )}
      {err && (
        <div className="text-[11.5px] text-accent-red break-words">{err}</div>
      )}
    </div>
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
  return (
    <div
      role="alert"
      className="rounded-md border border-accent-red/25 bg-accent-red/[0.06] px-2.5 py-2 text-[11.5px] text-accent-red"
    >
      <div>{summary}</div>
      {onRetryStop && (
        <button
          type="button"
          onClick={onRetryStop}
          disabled={busy}
          className="mt-1.5 h-7 px-2.5 rounded-md border border-accent-red/40 text-[12px] font-medium hover:bg-accent-red/10 disabled:opacity-50"
        >
          {busy ? "Stopping…" : "Retry stop"}
        </button>
      )}
      <details className="mt-1.5">
        <summary className="w-fit cursor-pointer select-none text-ink-300 hover:text-ink-100">
          Technical details
        </summary>
        <pre className="mt-1.5 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-inset p-2 font-mono text-[11px] text-accent-red">
          {message}
        </pre>
      </details>
    </div>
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
    <div className="space-y-1.5">
      <button
        type="button"
        onClick={() => (logs === null ? void load() : setLogs(null))}
        disabled={loading}
        className="text-[11.5px] text-ink-300 hover:text-accent-blue inline-flex items-center gap-1"
      >
        <FileText className="w-3.5 h-3.5" />
        {loading ? "Loading log…" : logs === null ? "App log" : "Hide app log"}
      </button>
      {err && (
        <div className="text-[11.5px] text-accent-red break-words">{err}</div>
      )}
      {logs !== null && (
        <pre className="max-h-64 overflow-auto whitespace-pre-wrap break-all rounded-md border border-line bg-inset p-2.5 font-mono text-[11px] text-ink-200">
          {logs.trim() || "The log is empty."}
        </pre>
      )}
    </div>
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
    <div className="space-y-1.5">
      <button
        type="button"
        onClick={toggle}
        className="text-[11.5px] text-ink-300 hover:text-accent-blue inline-flex items-center gap-1"
      >
        <Eye className="w-3.5 h-3.5" />
        {open ? "Hide connection" : "Connection & credentials"}
      </button>

      {open && (
        <div className="rounded-md border border-line bg-inset p-2.5 space-y-1.5 text-[12px]">
          <CopyLine label="Host (containers)" value={fromContainers} />
          <CopyLine label="Host (host)" value={fromHost} />
          <CopyLine
            label="Port (internal)"
            value={String(instance.internalPort)}
          />
          <CopyLine label="Port (host)" value={String(instance.externalPort)} />

          {loading && <div className="text-ink-400">Loading credentials…</div>}
          {err && <div className="text-accent-red break-words">{err}</div>}

          {credentials && (
            <>
              {credentials.username && (
                <CopyLine label="User" value={credentials.username} />
              )}
              {credentials.password && (
                <SecretLine label="Password" value={credentials.password} />
              )}
              {credentials.database && (
                <CopyLine label="Database" value={credentials.database} />
              )}
              {!credentials.username &&
                !credentials.password &&
                !credentials.database && (
                  <div className="text-ink-400">No credentials required.</div>
                )}
            </>
          )}
        </div>
      )}
    </div>
  );
}

function CopyLine({ label, value }: { label: string; value: string }) {
  return (
    <div className="flex items-center gap-2">
      <span className="text-ink-400 w-40">{label}</span>
      <code className="flex-1 font-mono text-ink-100 break-all">{value}</code>
      <button
        type="button"
        onClick={() => void navigator.clipboard?.writeText(value)}
        className="text-[11px] text-ink-300 hover:text-ink-100"
      >
        copy
      </button>
    </div>
  );
}

function SecretLine({ label, value }: { label: string; value: string }) {
  const [shown, setShown] = useState(false);
  return (
    <div className="flex items-center gap-2">
      <span className="text-ink-400 w-40">{label}</span>
      <code className="flex-1 font-mono text-ink-100 break-all">
        {shown ? value : "•".repeat(Math.min(16, value.length || 8))}
      </code>
      <button
        type="button"
        onClick={() => setShown((current) => !current)}
        className="text-[11px] text-ink-300 hover:text-ink-100"
      >
        {shown ? "hide" : "show"}
      </button>
      <button
        type="button"
        onClick={() => void navigator.clipboard?.writeText(value)}
        className="text-[11px] text-ink-300 hover:text-ink-100"
      >
        copy
      </button>
    </div>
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
    <span
      className={`text-[10.5px] px-1.5 py-0.5 rounded border ${styles[status]}`}
    >
      {status}
    </span>
  );
}
