import type { KeyboardEvent as ReactKeyboardEvent } from "react";
import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import { useHarnessAuthRegistry } from "@/core/hooks/useHarnessAuthRegistry.ts";
import { useHarnessAccountSelection } from "@/core/hooks/useHarnessAccountSelection.ts";
import { useModelPicker } from "@/modules/chat/hooks/useModelPicker.ts";
import { useEffect, useId, useMemo, useRef, useState } from "react";
import type { AgentAuthProvider } from "@/core/models/auth.ts";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type {
  ComposerModelOption,
  ComposerProviderOption,
} from "@/modules/harnesses/models/harnessCapabilities.ts";
import type {
  ModelPickerEntry,
  ModelPickerView,
} from "@/modules/chat/models/modelPicker.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { Lock, Search, X } from "@/core/ui/web/icons.tsx";
import { ModelPickerAccountMenu } from "@/modules/chat/ui/web/composer/model-picker/ModelPickerAccountMenu.tsx";
import { ModelPickerRow } from "@/modules/chat/ui/web/composer/model-picker/ModelPickerRow.tsx";
import { ModelPickerSources } from "@/modules/chat/ui/web/composer/model-picker/ModelPickerSources.tsx";

/**
 * Choose a model for the chat. Arrows move through the results, Enter selects,
 * and Ctrl/Cmd with a digit selects that row.
 */
export function ModelPickerPanel({
  provider,
  model,
  providerOptions,
  modelOptions,
  authProviders,
  accountFor,
  canUse,
  onPickAccount,
  onChoose,
  refreshing,
  error,
  onRefresh,
  onClose,
  currentAccountId,
  height,
}: {
  provider: ChatProvider;
  model: string;
  providerOptions: readonly ComposerProviderOption[];
  modelOptions: readonly ComposerModelOption[];
  authProviders: readonly AgentAuthProvider[];
  accountFor: (provider: ChatProvider) => string;
  canUse: (provider: ChatProvider) => boolean;
  onPickAccount: (provider: ChatProvider, accountId: string) => void;
  onChoose: (entry: ModelPickerEntry) => void;
  refreshing: boolean;
  error: string;
  onRefresh: () => Promise<void>;
  onClose: () => void;
  currentAccountId: string;
  height: number;
}) {
  const { shortcutService } = useShortcutRules();
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const { accountsForProvider } = useHarnessAccountSelection();
  const { modelPickerService, favorites, toggleFavorite } = useModelPicker();
  const { auth } = useAuthContext();
  const { showSettings } = useWorkspaceContext();
  const [view, setView] = useState<ModelPickerView>({
    kind: "provider",
    provider,
  });
  const [query, setQuery] = useState("");
  const currentAccount = accountsForProvider(
    authProviders,
    provider,
  )?.items.find((account) => account.id === currentAccountId);
  const currentKey = modelPickerService.key(provider, model);
  const entries = useMemo(
    () =>
      modelPickerService.entries(providerOptions, {
        provider,
        model,
        options: modelOptions,
      }),
    [providerOptions, provider, model, modelOptions],
  );
  const currentModel = entries.find((entry) => entry.key === currentKey);
  const currentProviderLabel =
    providerOptions.find((option) => option.value === provider)?.label ||
    provider;
  const currentSelection = [
    currentProviderLabel,
    currentAccount?.label,
    currentModel?.label || model || "Auto",
  ]
    .filter(Boolean)
    .join(" / ");
  const available = modelPickerService.forAccounts(entries, (target) => {
    const selected = accountFor(target);
    return accountsForProvider(authProviders, target)?.items.find(
      (item) => item.id === selected,
    )?.modelProvider;
  });
  const rows = modelPickerService.visible(available, view, query, favorites);
  const [highlight, setHighlight] = useState(() =>
    Math.max(
      0,
      rows.findIndex((row) => row.key === currentKey),
    ),
  );
  const active = Math.min(highlight, Math.max(0, rows.length - 1));
  const listId = useId();
  const searchRef = useRef<HTMLInputElement>(null);
  const listRef = useRef<HTMLUListElement>(null);
  // A touch keyboard would cover half the sheet before anything is chosen.
  const touch =
    typeof window !== "undefined" &&
    window.matchMedia("(pointer: coarse)").matches;

  useEffect(() => {
    if (!touch) searchRef.current?.focus();
  }, []);
  useEffect(() => {
    listRef.current
      ?.querySelector<HTMLElement>(`[data-index="${active}"]`)
      ?.scrollIntoView({ block: "nearest" });
  }, [active, view, query]);

  const searching = query.trim().length > 0;
  const viewed =
    view.kind === "provider"
      ? providerOptions.find((option) => option.value === view.provider)
      : undefined;
  const viewedAuth = authProviders.find(
    (entry) => entry.provider === viewed?.value,
  );
  const accounts = viewed
    ? accountsForProvider(authProviders, viewed.value)
    : undefined;
  const needsSignIn =
    !!viewedAuth &&
    harnessAuthRegistryService.statusKind(viewedAuth) === "unconfigured" &&
    !(accounts?.defaultAllowed === false && accounts.items.length === 0);
  const chosenAccount = viewed ? accountFor(viewed.value) : "";
  const noAccounts =
    !searching &&
    !!viewed &&
    !viewed.disabled &&
    accounts?.defaultAllowed === false &&
    accounts.items.length === 0;

  function show(next: ModelPickerView) {
    setView(next);
    setQuery("");
    setHighlight(0);
    if (!touch) searchRef.current?.focus();
  }

  // Number shortcuts work throughout the picker. Arrow keys and Enter act on search.
  function onKeyDown(event: ReactKeyboardEvent) {
    if (shortcutService.isDismiss(event.nativeEvent)) return;
    if ((event.metaKey || event.ctrlKey) && /^[1-9]$/.test(event.key)) {
      const row = rows[Number(event.key) - 1];
      if (!row) return;
      event.preventDefault();
      onChoose(row);
      return;
    }
    if (event.target !== searchRef.current) return;
    if (event.key === "ArrowDown" || event.key === "ArrowUp") {
      event.preventDefault();
      setHighlight(
        modelPickerService.step(
          active,
          event.key === "ArrowDown" ? 1 : -1,
          rows.length,
        ),
      );
    } else if (event.key === "Enter" && !event.nativeEvent.isComposing) {
      event.preventDefault();
      if (rows[active]) onChoose(rows[active]);
    }
  }

  const isMac =
    typeof navigator !== "undefined" &&
    /Mac|iPhone|iPad/.test(navigator.platform);

  return (
    <div
      className="model-picker menu-pop-up fixed md:max-h-[calc(100dvh-1.5rem)] z-50 flex flex-col md:absolute md:inset-x-auto md:bottom-full md:left-0 md:mb-2 md:w-[min(26rem,calc(100vw-1.5rem))]"
      style={{ height: `${height}px` }}
      role="dialog"
      aria-label="Choose a model"
      onKeyDown={onKeyDown}
    >
      <div className="flex min-h-0 min-w-0 flex-1 flex-col md:flex-row">
        <ModelPickerSources
          providerOptions={providerOptions}
          view={view}
          searching={searching}
          refreshing={refreshing}
          onShow={show}
          onRefresh={onRefresh}
        />

        <div className="flex min-h-0 min-w-0 flex-1 flex-col">
          <div className="mx-3 mb-2 flex flex-none items-center gap-1 border-b border-line">
            <label className="model-picker-search flex-1">
              <Search
                className="h-4 w-4 flex-none text-ink-400"
                aria-hidden="true"
              />
              <input
                ref={searchRef}
                value={query}
                onInput={(event) => {
                  setQuery((event.currentTarget as HTMLInputElement).value);
                  setHighlight(0);
                }}
                placeholder="Search models..."
                aria-label="Search models"
                role="combobox"
                aria-expanded="true"
                aria-controls={listId}
                aria-activedescendant={
                  rows[active] ? `${listId}-${active}` : undefined
                }
                autoComplete="off"
                spellCheck={false}
              />
            </label>
            <button
              type="button"
              className="model-picker-icon-button"
              onClick={onClose}
              aria-label="Close model picker"
            >
              <X className="h-4 w-4" />
            </button>
          </div>

          <ModelPickerAccountMenu
            viewed={viewed}
            accounts={accounts}
            chosenAccount={chosenAccount}
            height={height}
            onPickAccount={onPickAccount}
          />

          {noAccounts ? (
            <p className="min-h-0 flex-1 overflow-y-auto px-5 py-8 text-center text-[13px] text-ink-300">
              No authorized accounts. Ask an administrator to grant account
              access.
            </p>
          ) : !searching && viewed?.disabled ? (
            <div className="min-h-0 flex-1 overflow-y-auto px-5 py-8 text-center">
              <Lock
                className="mx-auto h-5 w-5 text-accent-yellow"
                aria-hidden="true"
              />
              <p className="mt-2 text-[13px] font-medium text-ink-100">
                {viewed.label} unavailable
              </p>
              <p className="mt-1 text-[12px] leading-5 text-ink-400">
                {needsSignIn && !auth.isAdmin
                  ? `Ask a server administrator to set up ${viewed.label}.`
                  : viewed.disabledReason ||
                    "Log in before selecting this provider."}
              </p>
              {needsSignIn && auth.isAdmin && (
                <button
                  type="button"
                  className="btn btn-primary btn-lg mt-4"
                  onClick={() => showSettings("harnesses")}
                >
                  Open agent settings
                </button>
              )}
            </div>
          ) : (
            <ul
              ref={listRef}
              id={listId}
              role="listbox"
              aria-label="Models"
              className="min-h-0 flex-1 space-y-0.5 overflow-y-auto px-2 pb-2 touch-scroll scrollbar-thin"
            >
              {rows.map((row, index) => {
                const starred = favorites.has(row.key);
                const blocked = row.disabled || !canUse(row.provider);
                const account = accountsForProvider(
                  authProviders,
                  row.provider,
                )?.items.find((item) => item.id === accountFor(row.provider));
                const details = [
                  row.providerLabel,
                  account?.label,
                  row.custom ? "Custom model" : "",
                ]
                  .filter(Boolean)
                  .join(" / ");
                return (
                  <ModelPickerRow
                    key={row.key}
                    row={row}
                    index={index}
                    listId={listId}
                    highlighted={index === active}
                    selected={row.key === currentKey}
                    currentSelection={currentSelection}
                    blocked={blocked}
                    details={details}
                    starred={starred}
                    isMac={isMac}
                    onChoose={() => onChoose(row)}
                    onHighlight={() => setHighlight(index)}
                    onToggleFavorite={() => toggleFavorite(row.key)}
                  />
                );
              })}
              {rows.length === 0 && (
                <li
                  role="presentation"
                  className="px-4 py-8 text-center text-[12.5px] leading-5 text-ink-400"
                >
                  {searching
                    ? "No models match your search"
                    : view.kind === "favorites"
                      ? "Star a model to keep it here"
                      : "No models reported"}
                </li>
              )}
            </ul>
          )}

          {error && (
            <p
              className="flex-none truncate border-t border-line px-3 py-1.5 text-[11.5px] text-accent-red"
              role="status"
              title={error}
            >
              {error}
            </p>
          )}
        </div>
      </div>
    </div>
  );
}
