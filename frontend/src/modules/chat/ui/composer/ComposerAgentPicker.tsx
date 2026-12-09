import { useEffect, useLayoutEffect, useRef, useState } from "preact/hooks";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type {
  ComposerModelOption,
  ComposerProviderOption,
} from "@/modules/harnesses/models/harnessCapabilities.ts";
import type { ModelPickerEntry } from "@/modules/chat/models/modelPicker.ts";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { useHarnessAccountSelection } from "@/core/hooks/useHarnessAccountSelection.ts";
import { ChevronDown, Loader, Lock } from "@/core/ui/icons.tsx";
import { ProviderIcon } from "@/core/ui/ProviderIcon.tsx";
import { ModelPickerPanel } from "@/modules/chat/ui/composer/ModelPickerPanel.tsx";

/** Space kept between the open picker and the top of the window. */
const PICKER_TOP_GUTTER = 16;
const PICKER_MAX_HEIGHT = 416;

export function ComposerAgentPicker({
  provider,
  accountId,
  model,
  authProviders,
  streaming,
  providerOptions,
  modelOptions,
  loading,
  refreshing,
  error,
  onChange,
  onRefresh,
}: {
  provider: ChatProvider;
  accountId: string;
  model: string;
  authProviders: readonly AgentAuthProvider[];
  streaming: boolean;
  providerOptions: readonly ComposerProviderOption[];
  modelOptions: readonly ComposerModelOption[];
  loading: boolean;
  refreshing: boolean;
  error: string;
  onChange: (provider: ChatProvider, accountId: string, model: string) => void;
  onRefresh: () => Promise<void>;
}) {
  const { accountsForProvider, resolveProviderAccountId } =
    useHarnessAccountSelection();
  const { capitalize } = useTextFormat();

  const [open, setOpen] = useState(false);
  /** Accounts picked in this opening of the menu, by provider. */
  const [pickedAccounts, setPickedAccounts] = useState<Record<string, string>>(
    {},
  );
  const [height, setHeight] = useState(PICKER_MAX_HEIGHT);
  const rootRef = useRef<HTMLDivElement>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);

  const selectedProvider = providerOptions.find(
    (option) => option.value === provider,
  );
  const selectedAccounts = accountsForProvider(authProviders, provider);
  const effectiveAccountId = resolveProviderAccountId(
    selectedAccounts,
    accountId,
  );
  const selectedAccount = selectedAccounts?.items.find(
    (account) => account.id === effectiveAccountId,
  );
  const providerLabel =
    selectedProvider?.label || (provider ? capitalize(provider) : "Agent");
  const modelLabel =
    modelOptions.find((option) => option.value === model)?.label ||
    model ||
    "Auto";
  const unavailableReason = selectedProvider?.disabledReason;

  useEffect(() => {
    if (!open) return;
    function closeOnOutsideClick(event: MouseEvent) {
      const target = event.target as Node | null;
      if (target && !rootRef.current?.contains(target)) close();
    }
    window.addEventListener("mousedown", closeOnOutsideClick);
    return () => window.removeEventListener("mousedown", closeOnOutsideClick);
  }, [open]);

  useDismissShortcut(closeAndRestoreFocus, { enabled: open });

  useEffect(() => {
    if (loading || streaming) close();
  }, [loading, streaming]);

  // The menu opens upward, and a centred composer leaves less room above it.
  useLayoutEffect(() => {
    if (!open) return;
    function fit() {
      const top = rootRef.current?.getBoundingClientRect().top ?? 0;
      setHeight(
        Math.max(240, Math.min(PICKER_MAX_HEIGHT, top - PICKER_TOP_GUTTER)),
      );
    }
    fit();
    window.addEventListener("resize", fit);
    return () => window.removeEventListener("resize", fit);
  }, [open]);

  function openPicker() {
    setPickedAccounts({});
    setOpen(true);
  }

  function close() {
    setOpen(false);
  }

  function closeAndRestoreFocus() {
    close();
    triggerRef.current?.focus();
  }

  /** The account a model from `target` would run under. */
  function accountFor(target: ChatProvider): string {
    return (
      pickedAccounts[target] ??
      resolveProviderAccountId(
        accountsForProvider(authProviders, target),
        target === provider ? accountId : "",
      )
    );
  }

  /** Whether that account may be used: a filtered catalog lists exactly the
   *  accounts this member was granted. */
  function canUse(target: ChatProvider): boolean {
    const accounts = accountsForProvider(authProviders, target);
    if (accounts?.defaultAllowed === undefined) return true;
    const account = accountFor(target);
    return account
      ? accounts.items.some((item) => item.id === account)
      : accounts.defaultAllowed;
  }

  function chooseModel(entry: ModelPickerEntry) {
    if (streaming || loading || entry.disabled || !canUse(entry.provider))
      return;
    const nextAccountId = accountFor(entry.provider);
    closeAndRestoreFocus();
    if (
      entry.provider !== provider ||
      nextAccountId !== accountId ||
      entry.value !== model
    ) {
      onChange(entry.provider, nextAccountId, entry.value);
    }
  }

  const triggerLabel = [providerLabel, selectedAccount?.label, modelLabel]
    .filter(Boolean)
    .join(" · ");
  const triggerTitle = loading
    ? "Loading available providers, accounts, and models"
    : streaming
      ? "Cannot change provider, account, or model while streaming"
      : unavailableReason ||
        `${triggerLabel}. Choose provider, account, and model`;
  // The logo already says which agent it is; an account is named only when
  // there is more than one to confuse it with.
  const shortLabel = [
    (selectedAccounts?.items.length ?? 0) > 1 ? selectedAccount?.label : "",
    model ? modelLabel : `${providerLabel} · ${modelLabel}`,
  ]
    .filter(Boolean)
    .join(" · ");

  return (
    <div
      ref={rootRef}
      class="codex-agent-picker relative min-w-0 max-w-[15rem] flex-initial"
    >
      <button
        ref={triggerRef}
        type="button"
        onClick={() => (open ? close() : openPicker())}
        class={`flex h-8 w-full min-w-0 items-center gap-1.5 rounded-lg px-2 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-50
                ${open ? "bg-tint-active text-ink-50" : "text-ink-300 hover:bg-tint-strong hover:text-ink-100"}`}
        disabled={streaming || loading}
        title={triggerTitle}
        aria-label={`Model: ${triggerLabel}`}
        aria-haspopup="dialog"
        aria-expanded={open}
      >
        {loading ? (
          <Loader class="h-3.5 w-3.5 flex-none animate-spin text-ink-300" />
        ) : unavailableReason ? (
          <Lock class="h-3.5 w-3.5 flex-none text-accent-yellow" />
        ) : (
          <ProviderIcon provider={provider} class="h-3.5 w-3.5" />
        )}
        <span class="min-w-0 flex-1 truncate text-[12.5px] font-medium">
          {loading ? "Loading agents…" : shortLabel}
        </span>
        {!loading && <ChevronDown class="h-3 w-3 flex-none opacity-50" />}
      </button>

      {open && !loading && !streaming && (
        <>
          <button
            type="button"
            class="fixed inset-0 z-40 cursor-default bg-black/55 md:hidden"
            aria-label="Close model picker"
            tabIndex={-1}
            onClick={closeAndRestoreFocus}
          />
          <ModelPickerPanel
            provider={provider}
            model={model}
            providerOptions={providerOptions}
            modelOptions={modelOptions}
            authProviders={authProviders}
            accountFor={accountFor}
            canUse={canUse}
            onPickAccount={(target, account) =>
              setPickedAccounts((current) => ({
                ...current,
                [target]: account,
              }))
            }
            onChoose={chooseModel}
            refreshing={refreshing}
            error={error}
            onRefresh={onRefresh}
            currentAccountId={effectiveAccountId}
            onClose={closeAndRestoreFocus}
            height={height}
          />
        </>
      )}
    </div>
  );
}
