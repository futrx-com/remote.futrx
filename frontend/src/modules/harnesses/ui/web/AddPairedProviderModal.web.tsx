import { useEffect, useRef, useState } from "preact/hooks";
import type {
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";
import { Check, ExternalLink, Loader } from "@/core/ui/web/icons.web.tsx";
import { Modal } from "@/core/ui/web/Modal.web.tsx";
import { ProviderIcon } from "@/core/ui/web/ProviderIcon.web.tsx";
import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { ACCOUNT_LABEL_MAX_LENGTH } from "@/modules/harnesses/constants/web/accounts.web.ts";
import { usePairedProviderForm } from "@/modules/harnesses/hooks/web/usePairedProviderForm.web.ts";

const LABEL_CLASS = "text-xs uppercase tracking-[0.08em] text-ink-300";
const FIELD_CLASS =
  "theme-submenu-surface w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 text-sm text-ink-100 outline-none transition-[border-color,box-shadow] duration-150 placeholder:text-ink-400 focus:border-accent-blue/60 disabled:opacity-60";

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
  const familyGroupRef = useRef<HTMLDivElement>(null);
  const keyRef = useRef<HTMLInputElement>(null);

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

  useEffect(() => {
    // Focus after the pop animation has started, as other dialogs do.
    const timer = setTimeout(() => {
      familyGroupRef.current
        ?.querySelector<HTMLButtonElement>('[aria-checked="true"]')
        ?.focus();
    }, 60);
    return () => clearTimeout(timer);
  }, []);

  useEffect(() => {
    if (!provider) return;
    const timer = setTimeout(() => keyRef.current?.focus(), 0);
    return () => clearTimeout(timer);
  }, [provider]);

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

  function submitOnEnter(event: KeyboardEvent) {
    if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      void submit();
    }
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
          <button
            type="button"
            onClick={close}
            disabled={busy}
            class="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200 transition-colors hover:bg-tint hover:text-ink-100 disabled:opacity-45"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={() => void submit()}
            disabled={!ready || busy}
            class={`inline-flex items-center gap-[7px] rounded-lg border border-transparent px-[15px] py-2 text-[13px] font-medium transition-colors ${
              ready
                ? "bg-accent-blue text-on-accent"
                : "cursor-not-allowed bg-tint-strong text-ink-400"
            } ${busy ? "opacity-80" : ""}`}
          >
            {busy && <Loader class="h-3.5 w-3.5 animate-spin" />}
            {busy ? "Adding…" : "Add provider"}
          </button>
        </>
      }
    >
      <div class="flex flex-col gap-[7px]">
        <div id="add-paired-provider-family" class={LABEL_CLASS}>
          Run with
        </div>
        <div
          ref={familyGroupRef}
          role="radiogroup"
          aria-labelledby="add-paired-provider-family"
          class="flex gap-1 rounded-lg bg-tint p-1"
        >
          {families.map((item) => {
            const checked = item.family === family;
            return (
              <button
                key={item.family}
                type="button"
                role="radio"
                aria-checked={checked}
                onClick={() => chooseFamily(item.family)}
                disabled={busy}
                class={`flex-1 rounded-md px-3 py-1.5 text-[13px] font-medium transition-colors disabled:cursor-not-allowed ${
                  checked
                    ? "bg-tint-strong text-ink-50"
                    : "text-ink-300 hover:text-ink-100 disabled:hover:text-ink-300"
                }`}
              >
                {item.familyLabel}
              </button>
            );
          })}
        </div>
      </div>

      <div class="flex flex-col gap-[7px]">
        <div id="add-paired-provider-vendor" class={LABEL_CLASS}>
          Provider
        </div>
        {addable.length === 0 ? (
          <div class="rounded-[10px] border border-dashed border-line px-3 py-4 text-center text-[12.5px] text-ink-400">
            Every provider {current?.familyLabel ?? "this CLI"} can use is
            already added.
          </div>
        ) : (
          <div
            role="radiogroup"
            aria-labelledby="add-paired-provider-vendor"
            class="grid grid-cols-2 gap-2"
          >
            {addable.map((item) => {
              const checked = item.provider === provider;
              const vendor = pairedProviderForm.vendorName(item);
              return (
                <button
                  key={item.provider}
                  type="button"
                  role="radio"
                  aria-checked={checked}
                  title={vendor}
                  onClick={() => chooseProvider(item)}
                  disabled={busy}
                  class={`flex min-w-0 items-center gap-2.5 rounded-[10px] border px-2.5 py-2 text-left transition-colors disabled:cursor-not-allowed ${
                    checked
                      ? "border-accent-blue/50 bg-accent-blue/[0.08] text-ink-50"
                      : "border-line bg-tint text-ink-200 hover:bg-tint-strong hover:text-ink-100"
                  }`}
                >
                  <span class="grid h-8 w-8 flex-none place-items-center rounded-md border border-line bg-tint text-ink-200">
                    <ProviderIcon provider={item.provider} class="h-4 w-4" />
                  </span>
                  <span class="min-w-0 flex-1 truncate text-[13px] font-medium">
                    {vendor}
                  </span>
                  {checked && (
                    <Check class="h-3.5 w-3.5 flex-none text-accent-blue" />
                  )}
                </button>
              );
            })}
          </div>
        )}
      </div>

      {entry && (
        <>
          <div class="flex flex-col gap-[7px]">
            <label for="add-paired-provider-label" class={LABEL_CLASS}>
              Account label
            </label>
            <input
              id="add-paired-provider-label"
              value={label}
              maxLength={ACCOUNT_LABEL_MAX_LENGTH}
              onInput={(event) =>
                setLabel(
                  event.currentTarget.value.slice(0, ACCOUNT_LABEL_MAX_LENGTH),
                )
              }
              onKeyDown={submitOnEnter}
              placeholder={pairedProviderForm.vendorName(entry)}
              autocomplete="off"
              spellcheck={false}
              disabled={busy}
              class={FIELD_CLASS}
            />
            <div class="text-xs text-ink-400">
              Names this key where a chat picks its account.
            </div>
          </div>

          <div class="flex flex-col gap-[7px]">
            <div class="flex items-baseline justify-between gap-3">
              <label for="add-paired-provider-key" class={LABEL_CLASS}>
                {credentialLabel}
              </label>
              {createURL && (
                <a
                  href={createURL}
                  target="_blank"
                  rel="noreferrer"
                  class="inline-flex flex-none items-center gap-1 text-[12px] font-medium text-accent-blue hover:underline"
                >
                  <ExternalLink class="h-3.5 w-3.5" />
                  {entry.authentication.apiKey?.createLabel || "Create API key"}
                </a>
              )}
            </div>
            <input
              id="add-paired-provider-key"
              ref={keyRef}
              type="password"
              value={apiKey}
              onInput={(event) => setAPIKey(event.currentTarget.value)}
              onKeyDown={submitOnEnter}
              placeholder={credentialLabel}
              autocomplete="off"
              autocapitalize="off"
              autocorrect="off"
              spellcheck={false}
              disabled={busy}
              class={`${FIELD_CLASS} font-mono`}
            />
            <div class="text-xs text-ink-400">
              Remote checks the key with {pairedProviderForm.vendorName(entry)}{" "}
              before saving it, and never displays it again.
            </div>
          </div>
        </>
      )}

      {error && (
        <div
          role="alert"
          class="break-words rounded-[9px] border border-accent-red/25 bg-accent-red/[0.08] px-3 py-2 text-[12.5px] text-accent-red"
        >
          {error}
        </div>
      )}
    </Modal>
  );
}
