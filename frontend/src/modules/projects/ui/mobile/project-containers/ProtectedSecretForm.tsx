import type { ReactNode } from "react";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { BTN_GHOST, BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Select } from "@/core/ui/mobile/Select.tsx";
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
const CODE = "font-mono text-[11px] text-ink-300";
const INPUT =
  "w-full rounded border border-line bg-inset px-2.5 font-mono text-[13px] text-ink-50";
const AUTH_OPTIONS = Object.entries(PROTECTED_SECRET_AUTH_METHODS).map(
  ([value, { label }]) => ({ value, label }),
);
/** Names, addresses and rules are typed exactly, so no keyboard help. */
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
  const { draft, change, authName, advanced } = form;

  return (
    <Div className="gap-3 rounded-md border border-line bg-tint p-3">
      <Labelled label="Name">
        <Input
          {...EXACT}
          value={draft.key}
          onChangeText={(key) => change({ key })}
          placeholder="API_KEY"
          accessibilityLabel="Name"
          editable={!existing}
          className={`${INPUT} h-9 ${existing ? "opacity-60" : ""}`}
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
        <Input
          {...EXACT}
          secureTextEntry
          value={draft.value}
          onChangeText={(value) => change({ value })}
          placeholder={
            form.needsValue
              ? "Paste the key, token or password"
              : "Leave empty to keep the current value"
          }
          accessibilityLabel="Value"
          className={`${INPUT} h-9`}
        />
      </Labelled>
      <Labelled
        label="Site"
        hint="Where this key is used. Not sure? Ask your agent."
      >
        <Input
          {...EXACT}
          value={draft.baseUrl}
          onChangeText={(baseUrl) => change({ baseUrl })}
          placeholder="api.example.com"
          accessibilityLabel="Site"
          keyboardType="url"
          className={`${INPUT} h-9`}
        />
      </Labelled>
      <Div className="gap-2">
        <Button
          onClick={form.toggleAdvanced}
          accessibilityState={{ expanded: advanced }}
          className="flex h-7 items-center gap-1 self-start text-[11.5px] text-ink-300"
        >
          <Ico
            name={advanced ? "ChevronDown" : "ChevronRight"}
            className="h-3.5 w-3.5"
          />
          <Span>Advanced</Span>
        </Button>
        {advanced && (
          <Div className="gap-3">
            <Button
              accessibilityRole="checkbox"
              accessibilityState={{ checked: draft.outsideRuns }}
              onClick={() => change({ outsideRuns: !draft.outsideRuns })}
              className="flex items-start gap-2"
            >
              <Div
                className={`mt-0.5 h-4 w-4 items-center justify-center rounded border ${
                  draft.outsideRuns
                    ? "border-accent-blue bg-accent-blue"
                    : "border-line-strong"
                }`}
              >
                {draft.outsideRuns && (
                  <Ico name="Check" className="h-3 w-3 text-on-accent" />
                )}
              </Div>
              <Div className="flex-1 gap-0.5">
                <Span className={LABEL}>
                  Also let terminals and services use it
                </Span>
                <Span className={HINT}>
                  Then anything in this project&apos;s container can make the
                  allowed requests at any time, not only while an agent works.{" "}
                  <Span className={CODE}>setup.sh</Span> can always use it.
                </Span>
              </Div>
            </Button>
            <Div className="gap-1">
              <Div className="flex-row flex-wrap items-center gap-1">
                <Span className={`${LABEL} flex-1`}>Allowed requests</Span>
                {PROTECTED_SECRET_RULE_PRESETS.map((preset) => (
                  <Button
                    key={preset.label}
                    onClick={() => change({ rules: preset.rules })}
                    className="h-7 justify-center rounded px-2 text-[11px] text-ink-300"
                  >
                    {preset.label}
                  </Button>
                ))}
              </Div>
              <Input
                {...EXACT}
                value={draft.rules}
                onChangeText={(rules) => change({ rules })}
                accessibilityLabel="Allowed requests"
                multiline
                textAlignVertical="top"
                className={`${INPUT} max-h-48 min-h-16 py-1.5 leading-[1.45]`}
              />
              <Span className={HINT}>
                One per line, such as{" "}
                <Span className={CODE}>GET /servers/**</Span>. Paths start after
                the site address; <Span className={CODE}>*</Span> stands for one
                part and <Span className={CODE}>**</Span> for the rest. For Git,
                replace <Span className={CODE}>owner/repo</Span> with your
                repository, and use <Span className={CODE}>FETCH</Span> instead
                of <Span className={CODE}>PUSH</Span> to allow only cloning and
                pulling.
              </Span>
            </Div>
            <Labelled label="How the site expects it">
              <Select
                value={draft.authType}
                options={AUTH_OPTIONS}
                onChange={(value) =>
                  form.changeAuthType(value as ProtectedSecretAuthType)
                }
                ariaLabel="How the site expects it"
              />
            </Labelled>
            {authName && (
              <Labelled label={authName.label}>
                <Input
                  {...EXACT}
                  value={draft.authName}
                  onChangeText={(name) => change({ authName: name })}
                  placeholder={authName.placeholder}
                  accessibilityLabel={authName.label}
                  className={`${INPUT} h-9`}
                />
              </Labelled>
            )}
            <Labelled
              label="Address variable"
              hint="Agents find the address to send requests to in this environment variable."
            >
              <Input
                {...EXACT}
                value={draft.addressVariable}
                onChangeText={(addressVariable) => change({ addressVariable })}
                placeholder={form.defaultAddressVariable}
                accessibilityLabel="Address variable"
                className={`${INPUT} h-9`}
              />
            </Labelled>
          </Div>
        )}
      </Div>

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
