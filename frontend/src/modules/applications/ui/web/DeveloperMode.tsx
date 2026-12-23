import { useRef } from "react";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import type { ApplicationsController } from "@/modules/applications/hooks/useApplications.ts";
import { useDeveloperMode } from "@/modules/applications/hooks/useDeveloperMode.ts";

export function DeveloperMode({
  controller,
}: {
  controller: ApplicationsController;
}) {
  const confirm = useConfirm();
  const input = useRef<HTMLInputElement>(null);
  const { status, error, feedback, toggle, upload } =
    useDeveloperMode(controller);
  if (error)
    return (
      <p role="alert" className="text-xs text-accent-red">
        Developer Mode unavailable. {error}
      </p>
    );
  if (!status) return null;
  const warning =
    "Private apps are unverified. Their code can run with server privileges and access signed-in users’ sessions. Only upload code you trust.";
  const change = () =>
    confirm({
      title: status.enabled
        ? "Disable Developer Mode?"
        : "Enable Developer Mode?",
      message: status.enabled
        ? "This blocks new uploads and manual updates. Existing private apps stay available."
        : warning,
      confirmLabel: status.enabled ? "Disable" : "Enable",
      tone: status.enabled ? "neutral" : "danger",
      action: toggle,
    });
  return (
    <section className="space-y-2 rounded-xl border border-line p-3 text-xs text-ink-300">
      <div className="flex flex-wrap items-center gap-3">
        <span className="flex-1 font-medium text-ink-100">Developer Mode</span>
        {status.enabled && (
          <>
            <input
              ref={input}
              hidden
              type="file"
              accept=".zip,application/zip"
              aria-label="Private application ZIP"
              onChange={(event) => {
                const file = event.currentTarget.files?.[0];
                event.currentTarget.value = "";
                if (!file) return;
                void confirm({
                  title: "Upload private application?",
                  description: file.name,
                  message:
                    warning +
                    " A newer version replaces the matching private app and updates running installations.",
                  confirmLabel: "Upload",
                  pendingLabel: "Uploading…",
                  tone: "danger",
                  action: () => upload(file),
                });
              }}
            />
            <button
              type="button"
              className="rounded-md bg-tint px-3 py-1.5 text-ink-100 hover:bg-tint-strong"
              onClick={() => input.current?.click()}
            >
              Upload private application
            </button>
          </>
        )}
        <button
          type="button"
          role="switch"
          aria-label="Developer Mode"
          aria-checked={status.enabled}
          className="rounded-md bg-tint px-3 py-1.5 font-medium text-ink-100 hover:bg-tint-strong"
          onClick={() => void change()}
        >
          {status.enabled ? "On" : "Off"}
        </button>
      </div>
      {status.enabled && (
        <p>
          Choose the {status.target} ZIP from <code>tools/build</code>. Upload a
          newer version to update.
        </p>
      )}
      {!!status.legacy?.length && (
        <p>
          Inactive source apps preserved in{" "}
          <code>app-packages/legacy-source</code> — {status.legacy.join(", ")}.
          Rebuild each app before use.
        </p>
      )}
      {feedback && <p role="status">{feedback}</p>}
    </section>
  );
}
