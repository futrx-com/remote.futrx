import { useShortcutRules } from "@/core/hooks/useShortcutRules.ts";
import { useHarnessAuthRegistry } from "@/core/hooks/useHarnessAuthRegistry.ts";
import { useHarnessAccountSelection } from "@/core/hooks/useHarnessAccountSelection.ts";
import { useModelPicker } from "@/modules/chat/hooks/useModelPicker.ts";
import { useEffect, useId, useMemo, useRef, useState } from "preact/hooks";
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
import {
  Check,
  ChevronDown,
  Loader,
  Lock,
  RotateCcw,
  Search,
  Star,
  Users,
  X,
} from "@/core/ui/icons.tsx";
import { ProviderIcon } from "@/core/ui/ProviderIcon.tsx";

const SHORTCUT_ROWS = 9;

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
  const { modelPickerService, modelFavoritesState } = useModelPicker();
  const { auth } = useAuthContext();
  const { showSettings } = useWorkspaceContext();
  const [view, setView] = useState<ModelPickerView>({
    kind: "provider",
    provider,
  });
  const [query, setQuery] = useState("");
  const [favorites, setFavorites] = useState(() =>
    modelFavoritesState.readFavorites(),
  );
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
  const rows = modelPickerService.visible(entries, view, query, favorites);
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
  const accountMissing =
    !!chosenAccount &&
    !!accounts &&
    !accounts.items.some((item) => item.id === chosenAccount);
  const selectedAccount = accounts?.items.find(
    (account) => account.id === chosenAccount,
  );
  const accountMenuRef = useRef<HTMLDetailsElement>(null);
  const accountSummaryRef = useRef<HTMLElement>(null);
  useEffect(() => {
    function closeAccountListOutside(event: Event) {
      const accountMenu = accountMenuRef.current;
      if (
        accountMenu?.open &&
        event.target instanceof Node &&
        !accountMenu.contains(event.target)
      ) {
        accountMenu.open = false;
      }
    }

    document.addEventListener("pointerdown", closeAccountListOutside);
    document.addEventListener("focusin", closeAccountListOutside);
    return () => {
      document.removeEventListener("pointerdown", closeAccountListOutside);
      document.removeEventListener("focusin", closeAccountListOutside);
    };
  }, []);
  const showAccounts = !!viewed && !viewed.disabled && !!accounts?.items.length;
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
  function onKeyDown(event: KeyboardEvent) {
    if (shortcutService.isDismiss(event)) return;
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
    } else if (event.key === "Enter" && !event.isComposing) {
      event.preventDefault();
      if (rows[active]) onChoose(rows[active]);
    }
  }

  const isMac =
    typeof navigator !== "undefined" &&
    /Mac|iPhone|iPad/.test(navigator.platform);

  return (
    <div
      class="model-picker menu-pop-up fixed inset-x-3 bottom-[max(0.75rem,env(safe-area-inset-bottom))] z-50 flex flex-col md:absolute md:inset-x-auto md:bottom-full md:left-0 md:mb-2 md:w-[min(26rem,calc(100vw-1.5rem))]"
      style={{ height: `${height}px`, maxHeight: "calc(100dvh - 1.5rem)" }}
      role="dialog"
      aria-label="Choose a model"
      onKeyDown={onKeyDown}
    >
      <div class="flex min-h-0 min-w-0 flex-1 flex-col md:flex-row">
        <nav
          class="model-picker-sources no-scrollbar"
          aria-label="Model sources"
        >
          <button
            type="button"
            class="model-picker-source"
            aria-pressed={!searching && view.kind === "favorites"}
            onClick={() => show({ kind: "favorites" })}
            aria-label="Favorite models"
            title="Favorite models"
          >
            <Star class="h-5 w-5" aria-hidden="true" />
            <span>Favorites</span>
          </button>
          {[...providerOptions]
            .sort(
              (left, right) =>
                Number(!!left.disabled) - Number(!!right.disabled),
            )
            .map((option) => (
              <button
                key={option.value}
                type="button"
                class="model-picker-source"
                aria-pressed={
                  !searching &&
                  view.kind === "provider" &&
                  view.provider === option.value
                }
                onClick={() =>
                  show({ kind: "provider", provider: option.value })
                }
                aria-label={
                  option.disabled
                    ? `${option.label} (unavailable)`
                    : option.label
                }
                title={
                  option.disabled
                    ? `${option.label}: ${option.disabledReason || "Unavailable"}`
                    : option.label
                }
              >
                <ProviderIcon provider={option.value} class="h-5 w-5" />
                <span class="max-w-full truncate">{option.label}</span>
                {option.disabled && (
                  <Lock
                    class="absolute top-1 right-1 h-2.5 w-2.5"
                    aria-hidden="true"
                  />
                )}
              </button>
            ))}
          <button
            type="button"
            class="model-picker-source ml-auto disabled:opacity-50 md:ml-0 md:mt-auto"
            onClick={() => void onRefresh()}
            disabled={refreshing}
            aria-label={refreshing ? "Refreshing models" : "Refresh models"}
            title={refreshing ? "Refreshing models" : "Refresh models"}
          >
            {refreshing ? (
              <Loader
                class="h-4 w-4 motion-safe:animate-spin"
                aria-hidden="true"
              />
            ) : (
              <RotateCcw class="h-4 w-4" aria-hidden="true" />
            )}
            <span>Refresh</span>
          </button>
        </nav>

        <div class="flex min-h-0 min-w-0 flex-1 flex-col">
          <div class="mx-3 mb-2 flex flex-none items-center gap-1 border-b border-line">
            <label class="model-picker-search flex-1">
              <Search
                class="h-4 w-4 flex-none text-ink-400"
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
                autocomplete="off"
                spellcheck={false}
              />
            </label>
            <button
              type="button"
              class="model-picker-icon-button"
              onClick={onClose}
              aria-label="Close model picker"
            >
              <X class="h-4 w-4" />
            </button>
          </div>

          {showAccounts && (
            <details
              key={viewed.value}
              ref={accountMenuRef}
              class="model-picker-account group relative z-10 mx-3 mb-2 flex-none"
              onKeyDown={(event) => {
                if (
                  !shortcutService.isDismiss(event) ||
                  !event.currentTarget.open
                )
                  return;
                event.preventDefault();
                event.stopPropagation();
                event.currentTarget.open = false;
                accountSummaryRef.current?.focus();
              }}
            >
              <summary
                ref={accountSummaryRef}
                class="flex min-h-11 cursor-pointer list-none items-center gap-2.5 rounded-lg px-2.5 hover:bg-tint-strong"
              >
                <Users
                  class="h-4 w-4 flex-none text-ink-300"
                  aria-hidden="true"
                />
                <span class="min-w-0 flex-1">
                  <span class="block text-xs text-ink-300">Account</span>
                  <span class="block truncate text-[13px] font-medium text-ink-50">
                    {selectedAccount?.label || "Choose an account"}
                  </span>
                </span>
                <ChevronDown
                  class="h-4 w-4 flex-none text-ink-300 group-open:rotate-180"
                  aria-hidden="true"
                />
              </summary>
              <div
                role="group"
                aria-label={`${viewed.label} accounts`}
                class="absolute inset-x-0 top-full mt-1 space-y-0.5 overflow-y-auto rounded-lg border border-line bg-raised p-1 shadow-pop scrollbar-thin"
                style={{ maxHeight: `min(7rem, calc(${height}px - 10rem))` }}
              >
                {accounts.items.map((account) => (
                  <button
                    key={account.id}
                    type="button"
                    aria-pressed={account.id === chosenAccount}
                    class="flex min-h-11 w-full items-center gap-2 rounded-md px-2 text-left text-ink-100 hover:bg-tint-strong aria-pressed:bg-tint-active"
                    onClick={() => {
                      onPickAccount(viewed.value, account.id);
                      if (accountMenuRef.current)
                        accountMenuRef.current.open = false;
                      accountSummaryRef.current?.focus();
                    }}
                  >
                    <span class="min-w-0 flex-1">
                      <span class="block truncate text-[13px] font-medium">
                        {account.label}
                      </span>
                      {account.email && account.email !== account.label && (
                        <span class="block truncate text-xs text-ink-300">
                          {account.email}
                        </span>
                      )}
                    </span>
                    {account.id === chosenAccount && (
                      <Check class="h-4 w-4 flex-none" aria-hidden="true" />
                    )}
                  </button>
                ))}
              </div>
            </details>
          )}
          {showAccounts && accountMissing && (
            <p class="px-3 pt-1.5 text-[11.5px] text-accent-yellow">
              This chat's account is no longer available. Choose another.
            </p>
          )}

          {noAccounts ? (
            <p class="min-h-0 flex-1 overflow-y-auto px-5 py-8 text-center text-[13px] text-ink-300">
              No authorized accounts. Ask an administrator to grant account
              access.
            </p>
          ) : !searching && viewed?.disabled ? (
            <div class="min-h-0 flex-1 overflow-y-auto px-5 py-8 text-center">
              <Lock
                class="mx-auto h-5 w-5 text-accent-yellow"
                aria-hidden="true"
              />
              <p class="mt-2 text-[13px] font-medium text-ink-100">
                {viewed.label} unavailable
              </p>
              <p class="mt-1 text-[12px] leading-5 text-ink-400">
                {needsSignIn && !auth.isAdmin
                  ? `Ask a server administrator to set up ${viewed.label}.`
                  : viewed.disabledReason ||
                    "Log in before selecting this provider."}
              </p>
              {needsSignIn && auth.isAdmin && (
                <button
                  type="button"
                  class="btn btn-primary btn-lg mt-4"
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
              class="min-h-0 flex-1 space-y-0.5 overflow-y-auto px-2 pb-2 touch-scroll scrollbar-thin"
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
                  <li
                    key={row.key}
                    role="presentation"
                    class="model-picker-row"
                    data-highlighted={index === active ? "true" : undefined}
                    data-selected={row.key === currentKey ? "true" : undefined}
                  >
                    <button
                      type="button"
                      id={`${listId}-${index}`}
                      data-index={index}
                      role="option"
                      aria-selected={row.key === currentKey}
                      title={
                        row.key === currentKey ? currentSelection : undefined
                      }
                      disabled={blocked}
                      onClick={() => onChoose(row)}
                      onMouseMove={() => {
                        if (index !== active) setHighlight(index);
                      }}
                      class="flex min-h-11 min-w-0 flex-1 items-center gap-2 rounded-md py-2 pl-2 pr-1 text-left disabled:cursor-not-allowed disabled:opacity-45"
                    >
                      <span class="min-w-0 flex-1">
                        <span class="block truncate text-[13px] font-medium text-ink-50">
                          {row.label}
                        </span>
                        <span class="mt-0.5 flex items-center gap-1.5 text-xs text-ink-300">
                          <ProviderIcon
                            provider={row.provider}
                            class="h-3 w-3 flex-none"
                          />
                          <span class="truncate">{details}</span>
                        </span>
                      </span>
                      {row.key === currentKey && (
                        <Check
                          class="h-3.5 w-3.5 flex-none text-accent-blue"
                          aria-hidden="true"
                        />
                      )}
                      {index < SHORTCUT_ROWS && !blocked && (
                        <kbd
                          class="hidden flex-none rounded border border-line bg-tint-strong px-1.5 py-0.5 font-mono text-[11px] tabular-nums text-ink-300 md:block"
                          aria-hidden="true"
                        >
                          {isMac ? "⌘" : "Ctrl "}
                          {index + 1}
                        </kbd>
                      )}
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        setFavorites((current) => {
                          const next = modelPickerService.toggleFavorite(
                            current,
                            row.key,
                          );
                          modelFavoritesState.writeFavorites(next);
                          return next;
                        })
                      }
                      aria-pressed={starred}
                      aria-label={
                        starred
                          ? `Remove ${row.label} from favorites`
                          : `Add ${row.label} to favorites`
                      }
                      title={
                        starred ? "Remove from favorites" : "Add to favorites"
                      }
                      class={`model-picker-icon-button self-center
                              ${starred ? "text-accent-blue" : "text-ink-400 hover:text-ink-100"}`}
                    >
                      <Star
                        class={`h-4 w-4 ${starred ? "fill-current" : ""}`}
                      />
                    </button>
                  </li>
                );
              })}
              {rows.length === 0 && (
                <li
                  role="presentation"
                  class="px-4 py-8 text-center text-[12.5px] leading-5 text-ink-400"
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
              class="flex-none truncate border-t border-line px-3 py-1.5 text-[11.5px] text-accent-red"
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
