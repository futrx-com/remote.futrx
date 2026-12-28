import type { ReactNode, SyntheticEvent } from "react";
import { ChevronDown, ChevronRight } from "@/core/ui/web/icons.tsx";
import { Select } from "@/core/ui/web/Select.tsx";
import {
  PROTECTED_SECRET_AUTH_METHODS,
  PROTECTED_SECRET_RULE_PRESETS,
} from "@/modules/projects/constants/protectedSecret.ts";
import { useProtectedSecretForm } from "@/modules/projects/hooks/useProtectedSecretForm.ts";
import type {
  ProtectedSecret,
  ProtectedSecretAuthType,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

const LABEL = "text-[11.5px] text-ink-300";
const HINT = "text-[11px] leading-relaxed text-ink-400";
const INPUT =
  "w-full rounded border border-line bg-inset px-2.5 text-[13px] font-mono text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50 disabled:opacity-60";
const AUTH_OPTIONS = Object.entries(PROTECTED_SECRET_AUTH_METHODS).map(
  ([value, { label }]) => ({ value, label }),
);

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
  const { draft, change, authName, advanced } = form;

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
              ? "The site or how it expects the value changed, so enter the value again."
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

      <div className="space-y-2">
        <button
          type="button"
          onClick={form.toggleAdvanced}
          aria-expanded={advanced}
          className="flex items-center gap-1 text-[11.5px] text-ink-300 hover:text-ink-100"
        >
          {advanced ? (
            <ChevronDown className="w-3.5 h-3.5" />
          ) : (
            <ChevronRight className="w-3.5 h-3.5" />
          )}
          Advanced
        </button>
        {advanced && (
          <div className="space-y-3">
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
                  Then anything in this project&apos;s container can make the
                  allowed requests at any time, not only while an agent works.{" "}
                  <Code>setup.sh</Code> can always use it.
                </span>
              </span>
            </label>
            <div className="space-y-1">
              <div className="flex flex-wrap items-center gap-1">
                <span className={`${LABEL} mr-auto`}>Allowed requests</span>
                {PROTECTED_SECRET_RULE_PRESETS.map((preset) => (
                  <button
                    key={preset.label}
                    type="button"
                    onClick={() => change({ rules: preset.rules })}
                    className="h-7 px-2 rounded text-[11px] text-ink-300 hover:text-ink-100 hover:bg-tint-strong"
                  >
                    {preset.label}
                  </button>
                ))}
              </div>
              <textarea
                value={draft.rules}
                onInput={(event) =>
                  change({ rules: event.currentTarget.value })
                }
                aria-label="Allowed requests"
                rows={3}
                autoComplete="off"
                autoCapitalize="off"
                spellCheck={false}
                className={`${INPUT} min-h-16 max-h-48 py-1.5 resize-y leading-[1.45]`}
              />
              <p className={HINT}>
                One per line, such as <Code>GET /servers/**</Code>. Paths start
                after the site address; <Code>*</Code> stands for one part and{" "}
                <Code>**</Code> for the rest. For Git, replace{" "}
                <Code>owner/repo</Code> with your repository, and use{" "}
                <Code>FETCH</Code> instead of <Code>PUSH</Code> to allow only
                cloning and pulling.
              </p>
            </div>
            <div className="grid gap-3 sm:grid-cols-2 items-start">
              {/* Not a <label>: a click on an option would reopen the list. */}
              <div className="space-y-1">
                <span className={LABEL}>How the site expects it</span>
                <Select
                  value={draft.authType}
                  options={AUTH_OPTIONS}
                  onChange={(value) =>
                    form.changeAuthType(value as ProtectedSecretAuthType)
                  }
                  ariaLabel="How the site expects it"
                />
              </div>
              {authName && (
                <Labelled label={authName.label}>
                  <input
                    value={draft.authName}
                    onInput={(event) =>
                      change({ authName: event.currentTarget.value })
                    }
                    placeholder={authName.placeholder}
                    autoComplete="off"
                    autoCapitalize="off"
                    spellCheck={false}
                    className={`${INPUT} h-9`}
                  />
                </Labelled>
              )}
            </div>
            <Labelled
              label="Address variable"
              hint="Agents find the address to send requests to in this environment variable."
            >
              <input
                value={draft.addressVariable}
                onInput={(event) =>
                  change({ addressVariable: event.currentTarget.value })
                }
                placeholder={form.defaultAddressVariable}
                autoComplete="off"
                spellCheck={false}
                className={`${INPUT} h-9`}
              />
            </Labelled>
          </div>
        )}
      </div>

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

function Code({ children }: { children: string }) {
  return <span className="font-mono text-ink-300">{children}</span>;
}
