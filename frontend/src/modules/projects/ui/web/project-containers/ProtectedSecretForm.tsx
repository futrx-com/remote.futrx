import type { ReactNode, SyntheticEvent } from "react";
import { useProtectedSecretForm } from "@/modules/projects/hooks/useProtectedSecretForm.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

const LABEL = "text-[11.5px] text-ink-300";
const HINT = "text-[11px] leading-relaxed text-ink-400";
const INPUT =
  "w-full rounded border border-line bg-inset px-2.5 text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50 disabled:opacity-60";

/** Adds a protected secret, or edits `existing` without showing its value. */
export function ProtectedSecretForm({
  existing,
  takenKeys,
  onSave,
  onClose,
}: {
  existing?: ProtectedSecret;
  takenKeys: string[];
  onSave: (key: string, input: ProtectedSecretInput) => Promise<void>;
  onClose: () => void;
}) {
  const form = useProtectedSecretForm({
    existing,
    takenKeys,
    onSave,
    onClose,
  });
  const { draft, change } = form;

  const submit = (event: SyntheticEvent) => {
    event.preventDefault();
    void form.submit();
  };

  return (
    <form
      onSubmit={submit}
      className="rounded-md border border-line bg-tint p-3 space-y-3"
    >
      <div className="grid gap-3 sm:grid-cols-2 items-start">
        <Labelled label="Name">
          <input
            value={draft.key}
            onInput={(event) => change({ key: event.currentTarget.value })}
            placeholder="API_KEY"
            disabled={Boolean(existing)}
            autoComplete="off"
            spellCheck={false}
            className={`${INPUT} h-9`}
          />
        </Labelled>
        <Labelled
          label="Value"
          hint={
            existing && form.needsValue
              ? "The site changed, so enter the value again."
              : undefined
          }
        >
          <input
            type="password"
            value={draft.value}
            onInput={(event) => change({ value: event.currentTarget.value })}
            onPaste={(event) => {
              if (form.refusePaste(event.clipboardData.getData("text"))) {
                event.preventDefault();
              }
            }}
            placeholder={
              form.needsValue
                ? "Paste the key, token or password"
                : "Leave empty to keep the current value"
            }
            autoComplete="new-password"
            className={`${INPUT} h-9`}
          />
        </Labelled>
      </div>
      <Labelled
        label="Site"
        hint="Where this key is used. Not sure? Ask your agent."
      >
        <input
          value={draft.baseUrl}
          onInput={(event) => change({ baseUrl: event.currentTarget.value })}
          placeholder="api.example.com"
          inputMode="url"
          autoComplete="off"
          autoCapitalize="off"
          spellCheck={false}
          className={`${INPUT} h-9`}
        />
      </Labelled>

      <label className="flex items-start gap-2">
        <input
          type="checkbox"
          checked={draft.outsideRuns}
          onChange={(event) =>
            change({ outsideRuns: event.currentTarget.checked })
          }
          className="mt-0.5"
        />
        <span className="space-y-0.5">
          <span className={`block ${LABEL}`}>
            Also let terminals and services use it
          </span>
          <span className={`block ${HINT}`}>
            Then anything in this project&apos;s container can use it at any
            time, not only while an agent works.{" "}
            <span className="font-mono text-ink-300">setup.sh</span> can always
            use it.
          </span>
        </span>
      </label>

      {form.error && (
        <div role="alert" className="text-[11.5px] text-accent-red break-words">
          {form.error}
        </div>
      )}
      <div className="flex items-center gap-2">
        <button
          type="submit"
          disabled={form.submitting}
          className="btn btn-primary btn-sm text-[13px] font-medium disabled:opacity-50"
        >
          {form.submitting ? "Saving…" : "Save"}
        </button>
        <button
          type="button"
          onClick={onClose}
          disabled={form.submitting}
          className="btn btn-ghost btn-sm text-[13px] font-medium"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}

function Labelled({
  label,
  hint,
  children,
}: {
  label: string;
  hint?: string;
  children: ReactNode;
}) {
  return (
    <label className="block space-y-1">
      <span className={LABEL}>{label}</span>
      {children}
      {hint && <span className={`block ${HINT}`}>{hint}</span>}
    </label>
  );
}
