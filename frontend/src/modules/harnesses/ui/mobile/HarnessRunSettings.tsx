import { View } from "react-native";
import { useState } from "react";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon.tsx";
import { BTN, BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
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
      <Div className="items-center gap-2 px-4 py-9">
        <Ico name="SlidersHorizontal" className="h-6 w-6 text-ink-400" />
        <Span className="text-center text-[13px] font-semibold text-ink-100">
          No saved harness accounts
        </Span>
        <Span className="text-center text-[13px] text-ink-300">
          Save an account under Built-in or add an API key under Model providers
          to configure run settings.
        </Span>
      </Div>
    );
  return (
    <Div className="space-y-3">
      <Span className="px-1 text-[13px] leading-5 text-ink-300">
        These defaults apply to future runs across all projects. Manage who can
        use each account in Settings → Users.
      </Span>
      <Div
        accessibilityRole="radiogroup"
        accessibilityLabel="Configured harnesses"
        className="gap-1"
      >
        {providers.map((p) => {
          const chosen = current.provider === p.provider;
          return (
            <Button
              key={p.provider}
              accessibilityState={{ selected: chosen }}
              onClick={() => setSelected(p.provider)}
              className={`flex items-center gap-2.5 rounded-md border px-3 py-2.5 ${chosen ? "border-accent-blue/30 bg-accent-blue/10 text-ink-50" : "border-transparent text-ink-200"}`}
            >
              <ProviderIcon
                provider={p.provider}
                className="h-5 w-5 shrink-0"
              />
              <Span className="min-w-0 flex-1 text-[13px] font-medium">
                {p.label}
              </Span>
            </Button>
          );
        })}
      </Div>
      {providers.map((p) => (
        <View
          key={p.provider}
          className={p.provider === current.provider ? "" : "hidden"}
        >
          <RunEditor
            provider={p}
            active={active && p.provider === current.provider}
          />
        </View>
      ))}
    </Div>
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
      <Div accessibilityRole="alert" className="space-y-2 p-3">
        <Span className="text-sm text-accent-red">{error}</Span>
        <Button className={BTN} onClick={form.retry}>
          Retry
        </Button>
      </Div>
    ) : (
      <Span className="p-3 text-sm text-ink-300">Loading settings…</Span>
    );
  return (
    <Div className="rounded-lg border border-line bg-tint">
      <Div className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
        <Span
          accessibilityRole="header"
          className="text-[14px] font-semibold text-ink-50"
        >
          {provider.label} run settings
        </Span>
        <Button
          className="flex items-center gap-1.5 text-[12px] text-ink-200"
          disabled={saving || !Object.keys(values).length}
          onClick={form.reset}
        >
          <Ico name="RotateCcw" className="h-3.5 w-3.5" />
          <Span>Reset to defaults</Span>
        </Button>
      </Div>
      <Div className="min-w-0 divide-y divide-line px-4">
        {!settings.fields.length && (
          <Span className="py-4 text-sm text-ink-300">
            This harness has no configurable run settings.
          </Span>
        )}
        {settings.fields.map((field) => (
          <Field
            key={field.id}
            field={field}
            disabled={saving}
            value={String(values[field.id] ?? "")}
            change={(value) => form.change(field, value)}
          />
        ))}
      </Div>
      {!!error && (
        <Span
          accessibilityRole="alert"
          className="px-4 pb-3 text-[13px] text-accent-red"
        >
          {error}
        </Span>
      )}
      <Div className="flex flex-wrap items-center justify-end gap-3 border-t border-line px-4 py-3">
        <Div className="mr-auto flex items-center gap-1">
          {form.saved ? (
            <>
              <Ico name="Check" className="h-4 w-4 text-accent-green" />
              <Span className="text-[12px] text-accent-green">Saved</Span>
            </>
          ) : (
            <Span className="text-[12px] text-ink-300">
              {form.dirty ? "Unsaved changes" : ""}
            </Span>
          )}
        </Div>
        {form.dirty && (
          <Button
            disabled={saving}
            onClick={form.discard}
            className="text-[13px] text-ink-200"
          >
            Discard
          </Button>
        )}
        <Button
          disabled={saving || !form.dirty}
          className={BTN_PRIMARY}
          onClick={() => void form.save()}
        >
          {saving ? "Saving…" : "Save changes"}
        </Button>
      </Div>
    </Div>
  );
}

function Field({
  field,
  value,
  disabled,
  change,
}: {
  field: RunField;
  value: string;
  disabled: boolean;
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
  return (
    <Div className="space-y-2 py-4">
      <Span className="text-[13px] font-medium text-ink-100">
        {field.label}
      </Span>
      <Span className="text-[12px] leading-relaxed text-ink-300">
        {field.description}{" "}
        {field.sessionBound && "Applies to new sessions only."}
      </Span>
      {items ? (
        <Div
          accessibilityRole="radiogroup"
          accessibilityLabel={field.label}
          className="flex flex-wrap gap-1.5"
        >
          {[{ label: hint, value: "" }, ...items].map((choice) => (
            <Button
              key={choice.value}
              disabled={disabled}
              accessibilityState={{ selected: value === choice.value }}
              onClick={() => change(choice.value)}
              className={`rounded-md border px-2.5 py-1.5 text-[12.5px] ${value === choice.value ? "border-accent-blue/30 bg-accent-blue/10 text-ink-50" : "border-line bg-surface text-ink-200"}`}
            >
              {choice.label}
            </Button>
          ))}
        </Div>
      ) : (
        <Input
          accessibilityLabel={field.label}
          editable={!disabled}
          className="w-full rounded-md border border-line bg-surface px-2.5 py-2 text-[13px] text-ink-100"
          value={value}
          placeholder={hint}
          keyboardType={field.type === "number" ? "numeric" : "default"}
          autoCapitalize="none"
          autoCorrect={false}
          onChangeText={change}
        />
      )}
    </Div>
  );
}
