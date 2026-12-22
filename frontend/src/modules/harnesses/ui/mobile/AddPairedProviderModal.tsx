import { useState } from "react";
import { View, Linking } from "react-native";
import type {
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";
import { Modal } from "@/core/ui/mobile/Modal.tsx";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon.tsx";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { ACCOUNT_LABEL_MAX_LENGTH } from "@/modules/harnesses/constants/accounts.ts";
import { usePairedProviderForm } from "@/modules/harnesses/hooks/usePairedProviderForm.ts";

const LABEL_CLASS = "text-xs uppercase tracking-[0.08em] text-ink-300";
const FIELD_CLASS =
  "w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 text-sm text-ink-100";

// Adds a paired harness, such as "MiniMax (Claude)": pick the CLI that runs
// it, then a vendor that CLI can still add, then name and paste the vendor's
// key. The parent mounts it while open, so every opening starts blank.
export function AddPairedProviderModal({
  families,
  onClose,
}: {
  families: PairedHarnessFamily[];
  onClose: () => void;
}) {
  const { agentAuth } = useAuthContext();
  const { pairedProviderForm } = usePairedProviderForm();
  const [family, setFamily] = useState(() =>
    pairedProviderForm.initialFamily(families),
  );
  const [provider, setProvider] = useState("");
  const [label, setLabel] = useState("");
  const [apiKey, setAPIKey] = useState("");
  // Errors show only for a save made from this dialog, never one left over
  // from an earlier attempt.
  const [attempted, setAttempted] = useState(false);

  const current = families.find((item) => item.family === family);
  const addable = pairedProviderForm.addable(current);
  // Found among all of the family's vendors, not only the addable ones: a
  // successful save marks the vendor added just before the dialog closes.
  const entry = current?.providers.find((item) => item.provider === provider);
  const busy = !!entry && !!agentAuth.starting[entry.provider];
  const ready = !!entry && pairedProviderForm.canSubmit(label, apiKey);
  const error =
    entry && attempted ? agentAuth.actionErrors[entry.provider] : "";
  const credentialLabel = entry
    ? pairedProviderForm.credentialLabel(entry)
    : "";
  const createURL = entry?.authentication.apiKey?.createUrl;

  function chooseFamily(next: string) {
    if (busy || next === family) return;
    setFamily(next);
    setProvider("");
    setLabel("");
    setAPIKey("");
    setAttempted(false);
  }

  function chooseProvider(next: AgentAuthProvider) {
    if (busy || next.provider === provider) return;
    setLabel(pairedProviderForm.labelAfterPick(label, entry, next));
    setProvider(next.provider);
    setAPIKey("");
    setAttempted(false);
  }

  function close() {
    if (!busy) onClose();
  }

  async function submit() {
    if (!entry || !ready || busy) return;
    setAttempted(true);
    if (await agentAuth.saveAPIKey(entry.provider, apiKey.trim(), label.trim()))
      onClose();
  }

  return (
    <Modal
      open
      titleId="add-paired-provider-title"
      title="Add provider"
      subtitle={`Run ${families.map((item) => item.familyLabel).join(" or ")} with another provider's models, using your API key.`}
      busy={busy}
      onClose={close}
      footer={
        <>
          <Button
            onClick={close}
            disabled={busy}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200"
          >
            Cancel
          </Button>
          <Button
            onClick={() => void submit()}
            disabled={!ready || busy}
            className={`inline-flex items-center gap-[7px] rounded-lg border border-transparent px-[15px] py-2 text-[13px] font-medium ${
              ready
                ? "bg-accent-blue text-on-accent"
                : "bg-tint-strong text-ink-400"
            } ${busy ? "opacity-80" : ""}`}
          >
            {busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
            <Span>{busy ? "Adding…" : "Add provider"}</Span>
          </Button>
        </>
      }
    >
      <Div className="gap-[7px]">
        <Span className={LABEL_CLASS}>Run with</Span>
        <Div
          accessibilityRole="radiogroup"
          className="flex gap-1 rounded-lg bg-tint p-1"
        >
          {families.map((item) => {
            const checked = item.family === family;
            return (
              <Button
                key={item.family}
                accessibilityRole="radio"
                accessibilityState={{ checked }}
                onClick={() => chooseFamily(item.family)}
                disabled={busy}
                className={`flex-1 items-center rounded-md px-3 py-1.5 text-[13px] font-medium ${
                  checked ? "bg-tint-strong text-ink-50" : "text-ink-300"
                }`}
              >
                {item.familyLabel}
              </Button>
            );
          })}
        </Div>
      </Div>

      <Div className="gap-[7px]">
        <Span className={LABEL_CLASS}>Provider</Span>
        {addable.length === 0 ? (
          <Div className="rounded-[10px] border border-dashed border-line px-3 py-4">
            <Span className="text-center text-[12.5px] text-ink-400">
              Every provider {current?.familyLabel ?? "this CLI"} can use is
              already added.
            </Span>
          </Div>
        ) : (
          <Div accessibilityRole="radiogroup" className="flex flex-wrap gap-2">
            {addable.map((item) => {
              const checked = item.provider === provider;
              const vendor = pairedProviderForm.vendorName(item);
              return (
                <Button
                  key={item.provider}
                  accessibilityRole="radio"
                  accessibilityState={{ checked }}
                  label={vendor}
                  onClick={() => chooseProvider(item)}
                  disabled={busy}
                  className={`flex min-w-0 basis-[48%] flex-grow items-center gap-2.5 rounded-[10px] border px-2.5 py-2 ${
                    checked
                      ? "border-accent-blue/50 bg-accent-blue/[0.08] text-ink-50"
                      : "border-line bg-tint text-ink-200"
                  }`}
                >
                  <Div className="h-8 w-8 flex-none items-center justify-center rounded-md border border-line bg-tint text-ink-200">
                    <ProviderIcon
                      provider={item.provider}
                      className="h-4 w-4"
                    />
                  </Div>
                  <Span className="min-w-0 flex-1 truncate text-[13px] font-medium">
                    {vendor}
                  </Span>
                  {checked && (
                    <Ico
                      name="Check"
                      className="h-3.5 w-3.5 flex-none text-accent-blue"
                    />
                  )}
                </Button>
              );
            })}
          </Div>
        )}
      </Div>

      {entry && (
        <>
          <View className="gap-[7px]">
            <Span className={LABEL_CLASS}>Account label</Span>
            <Input
              value={label}
              maxLength={ACCOUNT_LABEL_MAX_LENGTH}
              onChangeText={(text) =>
                setLabel(text.slice(0, ACCOUNT_LABEL_MAX_LENGTH))
              }
              onSubmitEditing={() => void submit()}
              placeholder={pairedProviderForm.vendorName(entry)}
              autoComplete="off"
              spellCheck={false}
              editable={!busy}
              className={FIELD_CLASS}
            />
            <Span className="text-xs text-ink-400">
              Names this key where a chat picks its account.
            </Span>
          </View>

          <Div className="gap-[7px]">
            <Div className="flex items-baseline justify-between gap-3">
              <Span className={LABEL_CLASS}>{credentialLabel}</Span>
              {!!createURL && (
                <Button
                  onClick={() => void Linking.openURL(createURL)}
                  className="inline-flex flex-none items-center gap-1 text-[12px] font-medium text-accent-blue"
                >
                  <Ico name="ExternalLink" className="h-3.5 w-3.5" />
                  <Span>
                    {entry.authentication.apiKey?.createLabel ||
                      "Create API key"}
                  </Span>
                </Button>
              )}
            </Div>
            <Input
              secureTextEntry
              value={apiKey}
              onChangeText={setAPIKey}
              onSubmitEditing={() => void submit()}
              placeholder={credentialLabel}
              autoComplete="off"
              autoCapitalize="none"
              autoCorrect={false}
              spellCheck={false}
              editable={!busy}
              className={`${FIELD_CLASS} font-mono`}
            />
            <Span className="text-xs text-ink-400">
              Remote checks the key with {pairedProviderForm.vendorName(entry)}{" "}
              before saving it, and never displays it again.
            </Span>
          </Div>
        </>
      )}

      {!!error && (
        <Div
          accessibilityRole="alert"
          className="rounded-[9px] border border-accent-red/25 bg-accent-red/[0.08] px-3 py-2"
        >
          <Span className="text-[12.5px] text-accent-red">{error}</Span>
        </Div>
      )}
    </Modal>
  );
}
