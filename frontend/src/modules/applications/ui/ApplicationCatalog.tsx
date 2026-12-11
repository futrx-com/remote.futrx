import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useState } from "preact/hooks";
import type {
  AppApplication,
  AppInstallRun,
} from "@/modules/applications/models/application.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { useApplicationInstallForm } from "@/modules/applications/hooks/useApplicationInstallForm.ts";
import { AppIcon } from "@/modules/applications/ui/AppIcon.tsx";

import { ApplicationInstallRunCard } from "@/modules/applications/ui/ApplicationInstallRunCard.tsx";
import { Check, Loader, Plus, RotateCcw, Server } from "@/core/ui/icons.tsx";
import { CloseButton } from "@/core/ui/CloseButton.tsx";
import { EmptyState } from "@/core/ui/EmptyState.tsx";

export function CatalogGrid({
  applications,
  installedIds,
  failedIds,
  controller,
}: {
  applications: AppApplication[];
  installedIds: Set<string>;
  failedIds: Set<string>;
  controller: ApplicationsController;
}) {
  const [installing, setInstalling] = useState<AppApplication | null>(null);

  if (controller.catalogLoading && applications.length === 0) {
    return <EmptyState variant="dashed" text="Loading catalog…" />;
  }
  if (applications.length === 0) {
    return (
      <EmptyState
        variant="dashed"
        text="No applications available for this scope."
      />
    );
  }
  return (
    <>
      <div class="grid grid-cols-[repeat(auto-fit,minmax(min(100%,15rem),1fr))] items-stretch gap-3">
        {applications.map((application) => (
          <CatalogCard
            key={application.id}
            application={application}
            installed={installedIds.has(application.id)}
            failed={failedIds.has(application.id)}
            run={controller.installRuns.find(
              (run) => run.applicationId === application.id,
            )}
            onInstall={() => setInstalling(application)}
          />
        ))}
      </div>
      {installing && (
        <InstallDialog
          application={installing}
          onClose={() => setInstalling(null)}
          controller={controller}
          installed={installedIds.has(installing.id)}
        />
      )}
    </>
  );
}

function CatalogCard({
  application,
  installed,
  failed,
  run,
  onInstall,
}: {
  application: AppApplication;
  installed: boolean;
  failed: boolean;
  run?: AppInstallRun;
  onInstall: () => void;
}) {
  return (
    <article class="flex min-w-0 flex-col rounded-xl border border-line bg-surface p-4 transition-colors hover:border-line-strong hover:bg-tint/40">
      <div class="flex min-w-0 items-start gap-3">
        <div class="grid h-11 w-11 flex-none place-items-center rounded-xl border border-line bg-tint text-ink-100">
          <AppIcon application={application} class="h-5 w-5" />
        </div>
        <div class="min-w-0 flex-1 pt-0.5">
          <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
            <h3 class="truncate text-[14px] font-semibold text-ink-50">
              {application.name}
            </h3>
            {application.version && (
              <span class="rounded border border-line px-1.5 py-0.5 text-[10px] text-ink-400 font-mono">
                {application.version}
              </span>
            )}
            {/* An uploaded app installs exactly like a built-in one; the badge
                says where it came from, because that is what tells an admin it
                can be removed from this server. */}
            {application.source === "uploaded" && (
              <span
                title="Uploaded to this server"
                class="rounded-full bg-tint-strong px-2 py-0.5 text-[10px] font-medium text-ink-300"
              >
                Uploaded
              </span>
            )}
          </div>
        </div>
      </div>
      {application.description && (
        <p class="mt-3 flex-1 text-[12.5px] leading-relaxed text-ink-300 line-clamp-3">
          {application.description}
        </p>
      )}
      <div class="mt-auto flex justify-end pt-3">
        {run?.state === "running" ||
        (installed && run?.state === "succeeded") ? (
          <button
            type="button"
            onClick={onInstall}
            class="h-10 px-3 flex-none rounded-md border border-line text-ink-200 text-[12.5px] font-medium inline-flex items-center gap-1.5"
          >
            {run.state === "running" ? (
              <Loader class="w-3.5 h-3.5 animate-spin" />
            ) : (
              <Check class="w-3.5 h-3.5" />
            )}
            {run.state === "running" ? "View progress" : "View log"}
          </button>
        ) : installed ? (
          <span
            title="Already installed in this scope"
            class="h-10 px-3 flex-none rounded-md border border-line text-ink-400 text-[12.5px] font-medium inline-flex items-center gap-1.5"
          >
            <Check class="w-3.5 h-3.5" />
            Installed
          </span>
        ) : (
          <button
            type="button"
            onClick={onInstall}
            title={
              failed || run?.state === "failed"
                ? "The last install failed. Retrying removes that attempt and installs again."
                : undefined
            }
            class="h-10 px-3 flex-none rounded-md bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[12.5px] font-medium inline-flex items-center gap-1.5"
          >
            {failed || run?.state === "failed" ? (
              <RotateCcw class="w-3.5 h-3.5" />
            ) : (
              <Plus class="w-3.5 h-3.5" />
            )}
            {failed || run?.state === "failed" ? "Retry" : "Install"}
          </button>
        )}
      </div>
    </article>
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

  return (
    <div
      class="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4"
      onClick={onClose}
    >
      {/* The field list is as long as the application's env[] makes it, so the
          surface is capped to the viewport and the fields scroll inside it.
          The title and the buttons stay put: an install that cannot be
          confirmed because its button is below the fold is not installable. */}
      <form
        onSubmit={(event) => {
          if (busy) event.preventDefault();
          else void submit(event);
        }}
        onClick={(event) => event.stopPropagation()}
        class={`${application.env?.some((variable) => variable.format === "json") ? "max-w-2xl" : "max-w-md"} w-full min-w-0 max-h-[calc(100dvh-2rem)] flex flex-col rounded-lg border border-line bg-surface shadow-xl`}
      >
        <div class="flex-none flex items-center gap-2 px-4 pt-4 pb-3">
          <Server class="w-4 h-4 text-ink-200" />
          <h3 class="text-[14px] font-semibold text-ink-50">
            Install {application.name}
          </h3>
          <CloseButton onClick={onClose} class="ml-auto" />
        </div>

        <div class="flex-1 min-h-0 min-w-0 overflow-y-auto touch-scroll px-4 pb-3 space-y-3">
          {!busy && !succeeded && (
            <fieldset disabled={submitting} class="space-y-3">
              <label class="block space-y-1">
                <span class="text-[11.5px] text-ink-300">Display name</span>
                <input
                  value={name}
                  onInput={(event) =>
                    setName((event.target as HTMLInputElement).value)
                  }
                  class="w-full h-9 px-2.5 rounded border border-line bg-inset text-[13px] text-ink-50 focus:outline-none focus:border-accent-blue/50"
                />
              </label>

              {(application.env ?? []).map((variable) => (
                <label key={variable.key} class="block space-y-1">
                  <span class="text-[11.5px] text-ink-300">
                    {variable.label || variable.key}
                    {variable.required && (
                      <span class="text-accent-red"> *</span>
                    )}
                    {variable.generate === "password" && (
                      <span class="text-ink-400">
                        {" "}
                        — leave blank to auto-generate
                      </span>
                    )}
                  </span>
                  {variable.format === "json" ? (
                    <>
                      <textarea
                        value={env[variable.key] ?? variable.default ?? ""}
                        rows={16}
                        spellcheck={false}
                        onInput={(event) =>
                          setEnv((current) => ({
                            ...current,
                            [variable.key]: (
                              event.target as HTMLTextAreaElement
                            ).value,
                          }))
                        }
                        class="w-full min-h-48 px-2.5 py-2 rounded border border-line bg-inset text-[12px] leading-relaxed font-mono text-ink-50 focus:outline-none focus:border-accent-blue/50 resize-y"
                      />
                      <span class="block text-[11px] text-ink-400">
                        Edit the complete JSON object before installing.
                        {variable.secret &&
                          " The saved value is hidden from installed app details."}
                      </span>
                    </>
                  ) : (
                    <input
                      type={variable.secret ? "password" : "text"}
                      value={env[variable.key] ?? ""}
                      placeholder={
                        variable.default ? `default: ${variable.default}` : ""
                      }
                      autoComplete="off"
                      spellcheck={false}
                      onInput={(event) =>
                        setEnv((current) => ({
                          ...current,
                          [variable.key]: (event.target as HTMLInputElement)
                            .value,
                        }))
                      }
                      class="w-full h-9 px-2.5 rounded border border-line bg-inset text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
                    />
                  )}
                </label>
              ))}

              {asksForPort && (
                <label class="block space-y-1">
                  <span class="text-[11.5px] text-ink-300">
                    Host port{" "}
                    <span class="text-ink-400">
                      — blank auto-picks a free one (internal{" "}
                      {application.port.internal})
                    </span>
                  </span>
                  <input
                    value={externalPort}
                    inputMode="numeric"
                    placeholder={String(
                      application.port.defaultExternal ||
                        application.port.internal,
                    )}
                    onInput={(event) =>
                      setExternalPort((event.target as HTMLInputElement).value)
                    }
                    class="w-full h-9 px-2.5 rounded border border-line bg-inset text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
                  />
                </label>
              )}
            </fieldset>
          )}
          {run && <ApplicationInstallRunCard run={run} />}
          {run?.state === "running" && controller.error && (
            <div role="alert" class="text-[12px] text-accent-yellow">
              Could not refresh installation progress. The server may still be
              installing.
              <button
                type="button"
                onClick={() => void controller.reload()}
                class="ml-1 underline"
              >
                Reconnect
              </button>
            </div>
          )}
        </div>

        <div class="flex-none px-4 pt-3 pb-4 space-y-2 border-t border-line">
          {busy && (
            <p class="text-[12px] text-ink-300">
              You can close this dialog and return using View progress.
            </p>
          )}
          {/* A failed install carries the tail of the script's output, which
              runs to thousands of characters. It gets its own bounded, scrolling
              box: left to grow it squeezes the fields above it to nothing, and
              the reason for the failure is at the *end* of that output, so the
              box starts scrolled there. */}
          {err && (
            <div
              ref={(node) => {
                if (node) node.scrollTop = node.scrollHeight;
              }}
              class="max-h-24 overflow-y-auto touch-scroll rounded border border-accent-red/25 bg-accent-red/[0.06] px-2 py-1.5 text-[11.5px] leading-relaxed font-mono text-accent-red whitespace-pre-wrap break-all"
            >
              {err}
            </div>
          )}

          <div class="flex justify-end gap-2">
            <button
              type="button"
              onClick={onClose}
              class="h-9 px-3 rounded text-[13px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
            >
              {busy || succeeded ? "Close" : "Cancel"}
            </button>
            {!succeeded && (
              <button
                type="submit"
                disabled={busy}
                class="h-9 px-3.5 rounded bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[13px] font-medium disabled:opacity-50 inline-flex items-center gap-1.5"
              >
                {busy && <Loader class="w-3.5 h-3.5 animate-spin" />}
                {!busy && run?.state === "failed" && (
                  <RotateCcw class="w-3.5 h-3.5" />
                )}
                {busy
                  ? "Installing…"
                  : run?.state === "failed"
                    ? "Retry install"
                    : "Install"}
              </button>
            )}
          </div>
        </div>
      </form>
    </div>
  );
}
