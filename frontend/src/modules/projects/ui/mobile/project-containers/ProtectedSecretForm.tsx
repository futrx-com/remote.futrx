import type { ReactNode } from "react";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { BTN_GHOST, BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { useProtectedSecretForm } from "@/modules/projects/hooks/useProtectedSecretForm.ts";
import type {
  ProtectedSecret,
  ProtectedSecretInput,
} from "@/modules/projects/models/protectedSecret.ts";

const LABEL = "text-[11.5px] text-ink-300";
const HINT = "text-[11px] leading-relaxed text-ink-400";
const CODE = "font-mono text-[11px] text-ink-300";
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
            ? "The site changed, so enter the value again."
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
          <Span className={LABEL}>Also let terminals and services use it</Span>
          <Span className={HINT}>
            Then anything in this project&apos;s container can use it at any
            time, not only while an agent works.{" "}
            <Span className={CODE}>setup.sh</Span> can always use it.
          </Span>
        </Div>
      </Button>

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
