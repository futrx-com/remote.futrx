import type { ReactNode, SyntheticEvent } from "react";
import { Select } from "@/core/ui/web/Select.tsx";
import { SECRET_PROTOCOLS } from "@/modules/projects/constants/secretProtocols.ts";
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
            placeholder={draft.protocol === "http" ? "API_KEY" : "MY_ACCOUNT"}
            disabled={Boolean(existing)}
            autoComplete="off"
            spellCheck={false}
            className={`${INPUT} h-9`}
          />
        </Labelled>
        <div className="space-y-1">
          <span className={LABEL}>Protocol</span>
          <Select
            ariaLabel="Protocol"
            value={draft.protocol}
            onChange={form.selectProtocol}
            options={SECRET_PROTOCOLS}
            disabled={form.submitting}
          />
        </div>
        {form.fields.map(({ name, label, placeholder, hint, numeric }) => (
          <Labelled key={name} label={label} hint={hint}>
            <input
              value={draft[name]}
              onInput={(event) => change({ [name]: event.currentTarget.value })}
              placeholder={placeholder}
              inputMode={
                numeric ? "numeric" : name === "baseUrl" ? "url" : "text"
              }
              autoComplete="off"
              autoCapitalize="off"
              spellCheck={false}
              className={`${INPUT} h-9`}
            />
          </Labelled>
        ))}
        <Labelled label={form.valueLabel} hint={form.valueHint}>
          <input
            type="password"
            key={draft.protocol}
            value={
              draft.protocol === "ssh" && draft.value ? "••••••••" : draft.value
            }
            onInput={(event) =>
              change({
                value:
                  draft.protocol === "ssh" ? "" : event.currentTarget.value,
              })
            }
            onPaste={(event) => {
              const text = event.clipboardData.getData("text");
              if (draft.protocol === "ssh") {
                event.preventDefault();
                form.pasteKey(text);
              } else if (form.refusePaste(text)) {
                event.preventDefault();
              }
            }}
            placeholder={form.valuePlaceholder}
            autoComplete="new-password"
            className={`${INPUT} h-9`}
          />
        </Labelled>
      </div>
      <p className="text-[12px] leading-relaxed text-ink-300">{form.warning}</p>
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
