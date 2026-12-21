import { useState } from "react";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import { ProviderIcon } from "@/core/ui/web/ProviderIcon.tsx";
import { Check, RotateCcw, SlidersHorizontal } from "@/core/ui/web/icons.tsx";
import { useRunSettings } from "../../hooks/useRunSettings.ts";
import type { RunField } from "../../models/options.ts";

type Harness = Pick<AgentAuthProvider, "provider" | "label">;

export function HarnessRunSettings({
  providers,
  active,
}: {
  providers: Harness[];
  active: boolean;
}) {
  const [selected, setSelected] = useState("");
  const current =
    providers.find((p) => p.provider === selected) ?? providers[0];
  if (!current)
    return (
      <div className="space-y-2 px-4 py-9 text-center text-[13px] text-ink-300">
        <SlidersHorizontal className="mx-auto h-6 w-6 text-ink-400" />
        <p className="font-semibold text-ink-100">No saved harness accounts</p>
        <p>
          Save an account under Built-in or add an API key under Model providers
          to configure run settings.
        </p>
      </div>
    );
  return (
    <div className="space-y-3">
      <p className="px-1 text-[13px] leading-5 text-ink-300">
        These defaults apply to future runs across all projects. Manage who can
        use each account in Settings → Users.
      </p>
      <div className="grid grid-cols-1 gap-3 md:grid-cols-[minmax(155px,1fr)_minmax(0,2.6fr)]">
        <select
          className="w-full rounded-md border border-line bg-surface p-2 text-[13px] text-ink-100 md:hidden"
          aria-label="Configured harness"
          value={current.provider}
          onChange={(event) => setSelected(event.currentTarget.value)}
        >
          {providers.map((p) => (
            <option key={p.provider} value={p.provider}>
              {p.label}
            </option>
          ))}
        </select>
        <div
          className="hidden gap-1 overflow-auto md:flex md:max-h-[32rem] md:flex-col"
          role="group"
          aria-label="Configured harnesses"
        >
          {providers.map((p) => {
            const chosen = current.provider === p.provider;
            return (
              <button
                key={p.provider}
                type="button"
                aria-pressed={chosen}
                onClick={() => setSelected(p.provider)}
                className={`flex shrink-0 items-center gap-2.5 rounded-md border px-3 py-2.5 text-left ${chosen ? "border-accent-blue/30 bg-accent-blue/10 text-ink-50" : "border-transparent text-ink-200 hover:bg-tint"}`}
              >
                <ProviderIcon
                  provider={p.provider}
                  className="h-5 w-5 shrink-0"
                />
                <span className="min-w-0 break-words text-[13px] font-medium">
                  {p.label}
                </span>
              </button>
            );
          })}
        </div>
        <div className="min-w-0">
          {providers.map((p) => (
            <div key={p.provider} hidden={p.provider !== current.provider}>
              <RunEditor
                provider={p}
                active={active && p.provider === current.provider}
              />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function RunEditor({
  provider,
  active,
}: {
  provider: Harness;
  active: boolean;
}) {
  const form = useRunSettings(provider.provider, active);
  const { settings, values, error, saving } = form;
  if (!settings)
    return error ? (
      <div role="alert" className="space-y-2 p-3 text-sm text-accent-red">
        <p>{error}</p>
        <button className="btn" onClick={form.retry}>
          Retry
        </button>
      </div>
    ) : (
      <p className="p-3 text-sm text-ink-300">Loading settings…</p>
    );
  return (
    <form
      className="rounded-lg border border-line bg-tint"
      onSubmit={(event) => {
        event.preventDefault();
        void form.save();
      }}
    >
      <header className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <h3 className="text-[14px] font-semibold text-ink-50">
          {provider.label} run settings
        </h3>
        <button
          className="flex items-center gap-1.5 text-[12px] text-ink-200 hover:text-ink-50 disabled:opacity-50"
          disabled={saving || !Object.keys(values).length}
          type="button"
          onClick={form.reset}
        >
          <RotateCcw className="h-3.5 w-3.5" />
          Reset to defaults
        </button>
      </header>
      <fieldset disabled={saving} className="min-w-0 divide-y divide-line px-4">
        {!settings.fields.length && (
          <p className="py-4 text-sm text-ink-300">
            This harness has no configurable run settings.
          </p>
        )}
        {settings.fields.map((field) => (
          <Field
            key={field.id}
            field={field}
            value={String(values[field.id] ?? "")}
            change={(value) => form.change(field, value)}
          />
        ))}
      </fieldset>
      {error && (
        <p role="alert" className="px-4 pb-3 text-[13px] text-accent-red">
          {error}
        </p>
      )}
      <footer className="flex flex-wrap items-center justify-end gap-3 border-t border-line px-4 py-3">
        <span role="status" className="mr-auto text-[12px] text-ink-300">
          {form.saved ? (
            <span className="flex items-center gap-1 text-accent-green">
              <Check className="h-4 w-4" />
              Saved
            </span>
          ) : form.dirty ? (
            "Unsaved changes"
          ) : (
            ""
          )}
        </span>
        {form.dirty && (
          <button
            type="button"
            disabled={saving}
            onClick={form.discard}
            className="text-[13px] text-ink-200 hover:text-ink-50"
          >
            Discard
          </button>
        )}
        <button
          type="submit"
          disabled={saving || !form.dirty}
          className="btn btn-primary disabled:opacity-50"
        >
          {saving ? "Saving…" : "Save changes"}
        </button>
      </footer>
    </form>
  );
}

function Field({
  field,
  value,
  change,
}: {
  field: RunField;
  value: string;
  change: (raw: string) => void;
}) {
  const items =
    field.type === "bool"
      ? [
          { label: "Enabled", value: "true" },
          { label: "Disabled", value: "false" },
        ]
      : field.choices;
  const fallback =
    items?.find((c) => c.value === String(field.default))?.label ??
    field.default;
  const hint =
    fallback === undefined ? "Use harness default" : `Default · ${fallback}`;
  const style =
    "w-full rounded-md border border-line bg-surface px-2.5 py-2 text-[13px] text-ink-100 focus:border-accent-blue";
  return (
    <label className="block space-y-2 py-4">
      <span className="block text-[13px] font-medium text-ink-100">
        {field.label}
      </span>
      <span className="block text-[12px] leading-relaxed text-ink-300">
        {field.description}{" "}
        {field.sessionBound && "Applies to new sessions only."}
      </span>
      {items ? (
        <select
          className={style}
          aria-label={field.label}
          value={value}
          onChange={(e) => change(e.currentTarget.value)}
        >
          <option value="">{hint}</option>
          {items.map((c) => (
            <option key={c.value} value={c.value}>
              {c.label}
            </option>
          ))}
        </select>
      ) : (
        <input
          aria-label={field.label}
          className={style}
          value={value}
          placeholder={hint}
          type={field.type === "number" ? "number" : "text"}
          min={field.min}
          max={field.max}
          step="any"
          pattern={field.pattern}
          onInput={(e) => change(e.currentTarget.value)}
        />
      )}
    </label>
  );
}
