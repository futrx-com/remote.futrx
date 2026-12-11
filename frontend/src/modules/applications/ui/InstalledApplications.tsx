import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useMemo, useState } from "preact/hooks";
import type {
  AppCredentials,
  AppApplication,
  AppInstance,
  AppInstanceStatus,
} from "@/modules/applications/models/application.ts";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { ExtensionSlot } from "@/modules/applications/ui/ExtensionSlot.tsx";
import { Check, Eye, Play, Square, Trash, X } from "@/core/ui/icons.tsx";
import { AppIcon } from "@/modules/applications/ui/AppIcon.tsx";

import { IconButton } from "@/core/ui/IconButton.tsx";
import { EmptyState } from "@/core/ui/EmptyState.tsx";

export function InstalledList({
  controller,
}: {
  controller: ApplicationsController;
}) {
  const { instances, loading } = controller;
  const applicationsById = useMemo(
    () =>
      new Map(
        controller.catalog.map((application) => [application.id, application]),
      ),
    [controller.catalog],
  );
  if (loading && instances.length === 0) {
    return <EmptyState variant="dashed" text="Loading applications…" />;
  }
  if (instances.length === 0) {
    return (
      <EmptyState variant="dashed" text="No applications installed yet." />
    );
  }
  return (
    <div class="space-y-2">
      {instances.map((instance) => (
        <InstalledRow
          key={instance.id}
          instance={instance}
          application={applicationsById.get(instance.applicationId)}
          controller={controller}
        />
      ))}
    </div>
  );
}

function InstalledRow({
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
  const applicationHasContainer = hasContainer(application);
  const applicationHasPort = hasPortBinding(application);
  const connectionAssigned = hasAssignedConnection(instance, application);
  const lifecycleAction = instanceLifecycleAction(instance.status);
  const pendingUpgrade = pendingUpgradeVersion(instance, application);

  const remove = async () => {
    // The dialog owns the request: a failure is shown inside it so the user can
    // retry or back out, instead of closing and leaving an error behind a row.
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

  return (
    <article class="rounded-xl border border-line bg-surface p-4 space-y-3 transition-colors hover:border-line-strong">
      <div class="flex flex-wrap items-center gap-3 min-w-0">
        <span class="grid h-10 w-10 flex-none place-items-center rounded-lg border border-line bg-tint text-ink-100">
          <AppIcon
            application={
              application ?? { id: instance.applicationId, name: instance.name }
            }
            class="w-5 h-5"
          />
        </span>
        <span class="text-[14px] font-semibold text-ink-50 truncate">
          {instance.name}
        </span>
        <span class="rounded border border-line px-1.5 py-0.5 text-[10.5px] text-ink-400 font-mono">
          {instance.applicationId}
        </span>
        <StatusBadge status={instance.status} />
        {/* A stopped copy is the one place the installed version and the
            catalog's can drift: an upload upgrades what is running and leaves
            stopped apps for their owner to bring back up. */}
        {pendingUpgrade && (
          <span
            title={`Installed at ${instance.applicationVersion || "an unknown version"}. Starting it re-runs the install script at ${pendingUpgrade}.`}
            class="rounded-full border border-accent-yellow/30 bg-accent-yellow/[0.08] px-2 py-1 text-[10.5px] text-accent-yellow whitespace-nowrap"
          >
            {pendingUpgrade} on start
          </span>
        )}
        <div class="ml-auto flex items-center gap-1">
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
              onClick={() => void run(() => controller.stop(instance.id))}
              disabled={busy}
            >
              <Square class="w-3.5 h-3.5" />
            </IconButton>
          ) : lifecycleAction === "start" ? (
            <IconButton
              label="Start"
              title="Start"
              onClick={() => void run(() => controller.start(instance.id))}
              disabled={busy}
            >
              <Play class="w-3.5 h-3.5" />
            </IconButton>
          ) : null}
          <IconButton
            label="Uninstall"
            title="Uninstall"
            onClick={() => void remove()}
            disabled={busy}
            tone="danger"
          >
            <Trash class="w-3.5 h-3.5" />
          </IconButton>
        </div>
      </div>

      {connectionAssigned ? (
        <div class="flex flex-wrap items-center gap-2 border-t border-line pt-3 text-[12px] text-ink-300">
          <span class="text-ink-400">host</span>
          {editingPort ? (
            <span class="inline-flex items-center gap-1">
              <input
                value={portDraft}
                inputMode="numeric"
                onInput={(event) =>
                  setPortDraft((event.target as HTMLInputElement).value)
                }
                class="h-7 w-20 px-2 rounded border border-line bg-inset text-[12px] font-mono text-ink-50 focus:outline-none focus:border-accent-blue/50"
              />
              <IconButton
                label="Save port"
                title="Save port"
                onClick={savePort}
                disabled={busy}
              >
                <Check class="w-3.5 h-3.5" />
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
                <X class="w-3.5 h-3.5" />
              </IconButton>
            </span>
          ) : (
            <button
              type="button"
              onClick={() => setEditingPort(true)}
              title="Change host port"
              class="font-mono text-ink-100 hover:text-accent-blue underline decoration-dotted underline-offset-2"
            >
              {instance.bindAddress}:{instance.externalPort}
            </button>
          )}
          <span class="text-ink-400">→ container</span>
          <span class="font-mono text-ink-100">{instance.internalPort}</span>
          {instance.envPublic &&
            Object.entries(instance.envPublic).map(([key, value]) => (
              <span key={key} class="text-ink-400 font-mono">
                · {key}=<span class="text-ink-200">{value}</span>
              </span>
            ))}
        </div>
      ) : applicationHasPort ? (
        <div class="border-t border-line pt-3 text-[12px] text-ink-400">
          Connection details were not assigned before this attempt failed.
        </div>
      ) : (
        <div class="flex flex-wrap items-center gap-2 border-t border-line pt-3 text-[12px] text-ink-400">
          <span>{instanceSummary(application, running)}</span>
          {instance.envPublic &&
            Object.entries(instance.envPublic).map(([key, value]) => (
              <span key={key} class="font-mono">
                · {key}=<span class="text-ink-200">{value}</span>
              </span>
            ))}
        </div>
      )}

      {connectionAssigned && (
        <ConnectionDetails instance={instance} controller={controller} />
      )}

      {instance.error && instance.status === "error" && (
        <InstanceError message={instance.error} />
      )}
      {err && (
        <div class="text-[11.5px] text-accent-red break-words">{err}</div>
      )}
    </article>
  );
}

function InstanceError({ message }: { message: string }) {
  return (
    <div
      role="alert"
      class="rounded-md border border-accent-red/25 bg-accent-red/[0.06] px-2.5 py-2 text-[11.5px] text-accent-red"
    >
      <div>
        This attempt failed. Use Retry on its catalog card below, or uninstall
        the failed attempt.
      </div>
      <details class="mt-1.5">
        <summary class="w-fit cursor-pointer select-none text-ink-300 hover:text-ink-100">
          Technical details
        </summary>
        <pre class="mt-1.5 max-h-48 overflow-auto whitespace-pre-wrap break-all rounded bg-inset p-2 font-mono text-[11px] text-accent-red">
          {message}
        </pre>
      </details>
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
    <div class="space-y-1.5">
      <button
        type="button"
        onClick={toggle}
        class="text-[11.5px] text-ink-300 hover:text-accent-blue inline-flex items-center gap-1"
      >
        <Eye class="w-3.5 h-3.5" />
        {open ? "Hide connection" : "Connection & credentials"}
      </button>

      {open && (
        <div class="rounded-md border border-line bg-inset p-2.5 space-y-1.5 text-[12px]">
          <CopyLine label="Host (containers)" value={fromContainers} />
          <CopyLine label="Host (host)" value={fromHost} />
          <CopyLine
            label="Port (internal)"
            value={String(instance.internalPort)}
          />
          <CopyLine label="Port (host)" value={String(instance.externalPort)} />

          {loading && <div class="text-ink-400">Loading credentials…</div>}
          {err && <div class="text-accent-red break-words">{err}</div>}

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
                  <div class="text-ink-400">No credentials required.</div>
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
    <div class="flex items-center gap-2">
      <span class="text-ink-400 w-40">{label}</span>
      <code class="flex-1 font-mono text-ink-100 break-all">{value}</code>
      <button
        type="button"
        onClick={() => void navigator.clipboard?.writeText(value)}
        class="text-[11px] text-ink-300 hover:text-ink-100"
      >
        copy
      </button>
    </div>
  );
}

function SecretLine({ label, value }: { label: string; value: string }) {
  const [shown, setShown] = useState(false);
  return (
    <div class="flex items-center gap-2">
      <span class="text-ink-400 w-40">{label}</span>
      <code class="flex-1 font-mono text-ink-100 break-all">
        {shown ? value : "•".repeat(Math.min(16, value.length || 8))}
      </code>
      <button
        type="button"
        onClick={() => setShown((current) => !current)}
        class="text-[11px] text-ink-300 hover:text-ink-100"
      >
        {shown ? "hide" : "show"}
      </button>
      <button
        type="button"
        onClick={() => void navigator.clipboard?.writeText(value)}
        class="text-[11px] text-ink-300 hover:text-ink-100"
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
      class={`inline-flex items-center rounded-full border px-2 py-1 text-[10.5px] font-medium capitalize ${styles[status]}`}
    >
      {status}
    </span>
  );
}
