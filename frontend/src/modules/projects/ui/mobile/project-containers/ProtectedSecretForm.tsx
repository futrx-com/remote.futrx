import type { ReactNode } from "react";
import * as Clipboard from "expo-clipboard";
import { Select } from "@/core/ui/mobile/Select.tsx";
import { SECRET_PROTOCOLS } from "@/modules/projects/constants/secretProtocols.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import {
  BTN_GHOST,
  BTN_PRIMARY,
  BTN_SECONDARY,
} from "@/core/ui/mobile/buttonClasses.ts";
import { useProtectedSecretForm } from "@/modules/projects/hooks/useProtectedSecretForm.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

const LABEL = "text-[11.5px] text-ink-300";
const HINT = "text-[11px] leading-relaxed text-ink-400";
const INPUT =
  "w-full rounded border border-line bg-inset px-2.5 font-mono text-[13px] text-ink-50";
/** Names and addresses are typed exactly, so no keyboard help. */
const EXACT = {
  autoComplete: "off",
  autoCapitalize: "none",
  autoCorrect: false,
  spellCheck: false,
} as const;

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

  return (
    <Div className="gap-3 rounded-md border border-line bg-tint p-3">
      <Labelled label="Name">
        <Input
          {...EXACT}
          value={draft.key}
          onChangeText={(key) => change({ key })}
          placeholder={draft.protocol === "http" ? "API_KEY" : "MY_ACCOUNT"}
          accessibilityLabel="Name"
          editable={!existing}
          className={`${INPUT} h-9 ${existing ? "opacity-60" : ""}`}
        />
      </Labelled>
      <Labelled label="Protocol">
        <Select
          ariaLabel="Protocol"
          value={draft.protocol}
          onChange={form.selectProtocol}
          options={SECRET_PROTOCOLS}
          wrapperClass="h-9 w-full"
          disabled={form.submitting}
        />
      </Labelled>
      {form.fields.map(({ name, label, placeholder, hint, numeric }) => (
        <Labelled key={name} label={label} hint={hint}>
          <Input
            {...EXACT}
            value={draft[name]}
            onChangeText={(text) => change({ [name]: text })}
            placeholder={placeholder}
            accessibilityLabel={label}
            keyboardType={
              numeric ? "number-pad" : name === "baseUrl" ? "url" : "default"
            }
            className={`${INPUT} h-9`}
          />
        </Labelled>
      ))}
      <Labelled label={form.valueLabel} hint={form.valueHint}>
        {draft.protocol === "ssh" ? (
          <Button
            onClick={() => {
              if (draft.value) change({ value: "" });
              else
                void Clipboard.getStringAsync().then(form.pasteKey, () =>
                  form.pasteKey(""),
                );
            }}
            disabled={form.submitting}
            className={BTN_SECONDARY}
          >
            {draft.value ? "Clear pasted key" : "Paste private key"}
          </Button>
        ) : (
          <Input
            {...EXACT}
            secureTextEntry
            value={draft.value}
            onChangeText={(value) => change({ value })}
            placeholder={form.valuePlaceholder}
            accessibilityLabel={form.valueLabel}
            className={`${INPUT} h-9`}
          />
        )}
      </Labelled>
      <Span className="text-[12px] leading-relaxed text-ink-300">
        {form.warning}
      </Span>
      {!!form.error && (
        <Div
          accessibilityRole="alert"
          className="text-[11.5px] text-accent-red"
        >
          {form.error}
        </Div>
      )}
      <Div className="flex-row items-center gap-2">
        <Button
          onClick={() => void form.submit()}
          disabled={form.submitting}
          className={`${BTN_PRIMARY} h-8 px-2.5`}
        >
          {form.submitting ? "Saving…" : "Save"}
        </Button>
        <Button
          onClick={onClose}
          disabled={form.submitting}
          className={`${BTN_GHOST} h-8 px-2.5`}
        >
          Cancel
        </Button>
      </Div>
    </Div>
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
    <Div className="gap-1">
      <Span className={LABEL}>{label}</Span>
      {children}
      {!!hint && <Span className={HINT}>{hint}</Span>}
    </Div>
  );
}
