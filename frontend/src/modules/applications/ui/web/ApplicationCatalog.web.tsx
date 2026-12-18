import { useApplicationPresentation } from "@/modules/applications/hooks/useApplicationPresentation.ts";
import { useState } from "react";
import type {
  AppApplication,
  AppInstallRun,
} from "@/modules/applications/models/application.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { useApplicationInstallForm } from "@/modules/applications/hooks/useApplicationInstallForm.ts";

import { ApplicationPermissions } from "@/modules/applications/ui/web/ApplicationPermissions.web.tsx";
import { ApplicationInstallRunCard } from "@/modules/applications/ui/web/ApplicationInstallRunCard.web.tsx";
import {
  Check,
  Loader,
  Plus,
  RotateCcw,
  Server,
} from "@/core/ui/web/icons.web.tsx";
import { CloseButton } from "@/core/ui/web/CloseButton.web.tsx";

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
        <button
          type="button"
          onClick={() => setOpen(true)}
          className="h-8 px-2.5 flex-none rounded border border-line text-ink-200 text-[12px] font-medium inline-flex items-center gap-1"
        >
          {run.state === "running" ? (
            <Loader className="w-3.5 h-3.5 animate-spin" />
          ) : (
            <Check className="w-3.5 h-3.5" />
          )}
          {run.state === "running" ? "View progress" : "View log"}
        </button>
      ) : installed ? null : (
        <button
          type="button"
          onClick={() => setOpen(true)}
          disabled={controller.loading || Boolean(controller.error)}
          title={
            failed || run?.state === "failed"
              ? "The last install failed. Retrying removes that attempt and installs again."
              : undefined
          }
          className="h-8 px-2.5 flex-none rounded bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[12px] font-medium inline-flex items-center gap-1"
        >
          {failed || run?.state === "failed" ? (
            <RotateCcw className="w-3.5 h-3.5" />
          ) : (
            <Plus className="w-3.5 h-3.5" />
          )}
          {failed || run?.state === "failed"
            ? "Retry"
            : controller.scope === "global"
              ? "Install globally"
              : "Install in project"}
        </button>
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
      className="fixed inset-0 z-50 grid grid-rows-[minmax(0,1fr)] place-items-center bg-black/60 safe-dialog"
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
        className={`${application.env?.some((variable) => variable.format === "json") ? "max-w-2xl" : "max-w-md"} w-full min-w-0 max-h-full flex flex-col rounded-lg border border-line bg-surface shadow-xl`}
      >
        <div className="flex-none flex items-center gap-2 px-4 pt-4 pb-3">
          <Server className="w-4 h-4 text-ink-200" />
          <h3 className="text-[14px] font-semibold text-ink-50">
            Install {application.name}
          </h3>
          <CloseButton onClick={onClose} className="ml-auto" />
        </div>

        <div className="flex-1 min-h-0 min-w-0 overflow-y-auto touch-scroll px-4 pb-3 space-y-3">
          {!busy && !succeeded && (
            <fieldset disabled={submitting} className="space-y-3">
              <label className="block space-y-1">
                <span className="text-[11.5px] text-ink-300">Display name</span>
                <input
                  value={name}
                  onInput={(event) =>
                    setName((event.target as HTMLInputElement).value)
                  }
                  className="w-full h-9 px-2.5 rounded border border-line bg-inset text-[13px] text-ink-50 focus:outline-none focus:border-accent-blue/50"
                />
              </label>

              {(application.env ?? []).map((variable) => (
                <label key={variable.key} className="block space-y-1">
                  <span className="text-[11.5px] text-ink-300">
                    {variable.label || variable.key}
                    {variable.required && (
                      <span className="text-accent-red"> *</span>
                    )}
                    {variable.generate === "password" && (
                      <span className="text-ink-400">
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
                        spellCheck={false}
                        onInput={(event) =>
                          setEnv((current) => ({
                            ...current,
                            [variable.key]: (
                              event.target as HTMLTextAreaElement
                            ).value,
                          }))
                        }
                        className="w-full min-h-48 px-2.5 py-2 rounded border border-line bg-inset text-[12px] leading-relaxed font-mono text-ink-50 focus:outline-none focus:border-accent-blue/50 resize-y"
                      />
                      <span className="block text-[11px] text-ink-400">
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
                      spellCheck={false}
                      onInput={(event) =>
                        setEnv((current) => ({
                          ...current,
                          [variable.key]: (event.target as HTMLInputElement)
                            .value,
                        }))
                      }
                      className="w-full h-9 px-2.5 rounded border border-line bg-inset text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
                    />
                  )}
                </label>
              ))}

              {asksForPort && (
                <label className="block space-y-1">
                  <span className="text-[11.5px] text-ink-300">
                    Host port{" "}
                    <span className="text-ink-400">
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
                    className="w-full h-9 px-2.5 rounded border border-line bg-inset text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
                  />
                </label>
              )}
            </fieldset>
          )}
          {!busy && !succeeded && (
            <ApplicationPermissions application={application} />
          )}
          {run && <ApplicationInstallRunCard run={run} />}
          {run?.state === "running" && controller.error && (
            <div role="alert" className="text-[12px] text-accent-yellow">
              Could not refresh installation progress. The server may still be
              installing.
              <button
                type="button"
                onClick={() => void controller.reload()}
                className="ml-1 underline"
              >
                Reconnect
              </button>
            </div>
          )}
        </div>

        <div className="flex-none px-4 pt-3 pb-4 space-y-2 border-t border-line">
          {busy && (
            <p className="text-[12px] text-ink-300">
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
              className="max-h-24 overflow-y-auto touch-scroll rounded border border-accent-red/25 bg-accent-red/[0.06] px-2 py-1.5 text-[11.5px] leading-relaxed font-mono text-accent-red whitespace-pre-wrap break-all"
            >
              {err}
            </div>
          )}

          <div className="flex justify-end gap-2">
            <button
              type="button"
              onClick={onClose}
              className="h-9 px-3 rounded text-[13px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
            >
              {busy || succeeded ? "Close" : "Cancel"}
            </button>
            {!succeeded && (
              <button
                type="submit"
                disabled={busy}
                className="h-9 px-3.5 rounded bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[13px] font-medium disabled:opacity-50 inline-flex items-center gap-1.5"
              >
                {busy && <Loader className="w-3.5 h-3.5 animate-spin" />}
                {!busy && run?.state === "failed" && (
                  <RotateCcw className="w-3.5 h-3.5" />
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
