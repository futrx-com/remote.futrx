import { ProviderIcon } from "@/core/ui/ProviderIcon.tsx";
import { useHarnessAuthRegistry } from "@/core/hooks/useHarnessAuthRegistry.ts";
import { Fragment } from "preact";
import { useEffect, useRef, useState } from "preact/hooks";
import type {
  AgentAuthAccountsSnapshot,
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";

import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import {
  Check,
  ExternalLink,
  Loader,
  Plus,
  Trash,
  Users,
} from "@/core/ui/icons.tsx";

export function HarnessAuthSettingsList({
  gateOnly = false,
}: {
  gateOnly?: boolean;
}) {
  const { agentAuth } = useAuthContext();
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const providers = gateOnly
    ? agentAuth.providers.filter(
        (entry) => entry.authentication.satisfiesAccessGate,
      )
    : agentAuth.providers;
  const families = gateOnly
    ? []
    : harnessAuthRegistryService.pairedFamilies(providers);

  if (agentAuth.loading && providers.length === 0) {
    return (
      <div class="flex items-center justify-center gap-2 py-8 text-sm text-ink-300">
        <Loader class="h-4 w-4 animate-spin" /> Loading harness authentication
      </div>
    );
  }

  if (agentAuth.error && providers.length === 0) {
    return (
      <div class="rounded border border-accent-red/25 bg-accent-red/[0.08] px-3 py-2 text-[12px] text-accent-red">
        {agentAuth.error}
      </div>
    );
  }

  return (
    <div class="space-y-3">
      {harnessAuthRegistryService.unpairedProviders(providers).map((entry) => (
        <AgentAuthSettings key={entry.provider} entry={entry} />
      ))}
      {families.length > 0 && <PairedProvidersSettings families={families} />}
    </div>
  );
}

// Claude Code or Codex run against another provider's models with the
// user's API key: a card for each provider with a saved key, which chats
// list as "MiniMax (Claude)", and a form to add one: pick the CLI, then the
// provider.
function PairedProvidersSettings({
  families,
}: {
  families: PairedHarnessFamily[];
}) {
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const [family, setFamily] = useState(families[0]?.family ?? "");
  const [choice, setChoice] = useState("");
  const [adding, setAdding] = useState("");
  const all = families.flatMap((item) => item.providers);
  const saved = all.filter((entry) =>
    harnessAuthRegistryService.hasSavedLogin(entry),
  );
  const available = (
    families.find((item) => item.family === family)?.providers ?? []
  ).filter((entry) => !harnessAuthRegistryService.hasSavedLogin(entry));
  const addingEntry = all.find(
    (entry) =>
      entry.provider === adding &&
      !harnessAuthRegistryService.hasSavedLogin(entry),
  );

  useEffect(() => {
    if (adding && !addingEntry) setAdding("");
  }, [adding, addingEntry]);

  return (
    <section class="space-y-3 rounded-md border border-line bg-tint p-3">
      <div>
        <div class="text-[14px] font-semibold leading-5 text-ink-100">
          Other models with your API key
        </div>
        <div class="mt-1 text-[12px] leading-relaxed text-ink-300">
          Run {families.map((item) => item.familyLabel).join(" or ")} with
          another provider's models. Each provider you add appears in the chat's
          agent list, such as "MiniMax (Claude)".
        </div>
      </div>
      {saved.map((entry) => (
        <AgentAuthSettings key={entry.provider} entry={entry} paired />
      ))}
      {addingEntry && (
        <AgentAuthSettings
          key={addingEntry.provider}
          entry={addingEntry}
          paired
          onAddCancelled={() => setAdding("")}
        />
      )}
      {!addingEntry && (
        <div class="flex flex-wrap items-center gap-2">
          <select
            value={family}
            onChange={(event) => {
              setFamily(event.currentTarget.value);
              setChoice("");
            }}
            aria-label="CLI"
            class="h-9 rounded border border-line bg-inset px-2 text-[13px] text-ink-50 focus:border-accent-blue/50 focus:outline-none"
          >
            {families.map((item) => (
              <option key={item.family} value={item.family}>
                {item.familyLabel}
              </option>
            ))}
          </select>
          <span class="text-[12px] text-ink-400">with</span>
          <select
            value={choice}
            onChange={(event) => setChoice(event.currentTarget.value)}
            aria-label="Model provider"
            disabled={available.length === 0}
            class="h-9 min-w-[12rem] rounded border border-line bg-inset px-2 text-[13px] text-ink-50 focus:border-accent-blue/50 focus:outline-none disabled:opacity-50"
          >
            <option value="">
              {available.length === 0
                ? "Every provider is added"
                : "Choose a provider…"}
            </option>
            {available.map((entry) => (
              <option key={entry.provider} value={entry.provider}>
                {entry.pairing?.vendor ?? entry.label}
              </option>
            ))}
          </select>
          <button
            type="button"
            onClick={() => {
              setAdding(choice);
              setChoice("");
            }}
            disabled={!choice}
            class="inline-flex h-9 items-center gap-1 rounded px-3 text-[12px] font-medium text-accent-blue hover:bg-tint-strong disabled:opacity-50"
          >
            <Plus class="h-3.5 w-3.5" /> Add provider
          </button>
        </div>
      )}
    </section>
  );
}

function AgentAuthSettings({
  entry,
  paired = false,
  onAddCancelled,
}: {
  entry: AgentAuthProvider;
  /** A paired harness, such as "MiniMax (Claude)": named by its label and
   *  removable with all its keys. */
  paired?: boolean;
  /** Set while a paired harness is being added: its key form starts open,
   *  and closing it without a key calls this. */
  onAddCancelled?: () => void;
}) {
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const confirm = useConfirm();

  const { agentAuth } = useAuthContext();
  const [code, setCode] = useState("");
  const [apiKey, setAPIKey] = useState("");
  const [apiKeyFormOpen, setAPIKeyFormOpen] = useState(false);
  const codeRef = useRef<HTMLTextAreaElement>(null);
  const loginActive = entry.status.login.active;
  const busy = !!agentAuth.starting[entry.provider];
  const managedCode = entry.authentication.mode === "managed-code";
  const managedDevice = entry.authentication.mode === "managed-device";
  const managedAPIKey = entry.authentication.mode === "managed-api-key";
  const managed = managedCode || managedDevice || managedAPIKey;
  const accountSwitching =
    harnessAuthRegistryService.supportsSavedAccounts(entry);
  const accounts = entry.status.accounts?.items;
  const activeAccountCount = accounts?.filter(
    (account) => account.active,
  ).length;
  const apiKeyCredentialLabel =
    entry.authentication.apiKey?.credentialLabel || `${entry.label} API key`;
  const loginInteractionActive =
    loginActive || (managedAPIKey && apiKeyFormOpen);
  const statusKind =
    accountSwitching && accounts?.length === 0
      ? "unconfigured"
      : harnessAuthRegistryService.statusKind(entry);
  const error =
    agentAuth.actionErrors[entry.provider] ||
    entry.status.login.error ||
    entry.status.warning ||
    "";
  const expiresAt = entry.status.login.expiresAt
    ? new Date(entry.status.login.expiresAt * 1000).toLocaleTimeString([], {
        hour: "numeric",
        minute: "2-digit",
      })
    : "";

  useEffect(() => {
    if (managedCode && loginActive && entry.status.login.awaitingCode) {
      setTimeout(() => codeRef.current?.focus(), 50);
    }
  }, [managedCode, loginActive, entry.status.login.awaitingCode]);

  function startLogin() {
    if (managedCode) {
      void agentAuth.startCodeLogin(entry.provider);
      return;
    }
    if (managedDevice) {
      void agentAuth.startDeviceLogin(entry.provider);
      return;
    }
    if (managedAPIKey) {
      setAPIKey("");
      setAPIKeyFormOpen(true);
    }
  }

  function submitCode() {
    const value = code.trim();
    if (!value) return;
    void agentAuth.submitCode(entry.provider, value);
  }

  function cancelCode() {
    setCode("");
    void agentAuth.cancelCodeLogin(entry.provider);
  }

  async function saveAPIKey() {
    const value = apiKey.trim();
    if (!value || busy) return;
    if (await agentAuth.saveAPIKey(entry.provider, value)) {
      setAPIKey("");
      setAPIKeyFormOpen(false);
    }
  }

  async function deleteAPIKey() {
    if (busy) return;
    if (await agentAuth.deleteAPIKey(entry.provider)) {
      setAPIKey("");
      setAPIKeyFormOpen(false);
    }
  }

  function removePaired() {
    void confirm({
      title: `Remove ${entry.label}?`,
      description: `Every saved ${entry.pairing?.vendor ?? entry.label} key for ${entry.label} will be deleted from Remote.`,
      message: (
        <>
          Chats stop listing {entry.label} until you add a key again. Chats that
          used it keep their history.
        </>
      ),
      confirmLabel: "Remove",
      pendingLabel: "Removing...",
      tone: "danger",
      action: async () => {
        const removed = await agentAuth.deleteAPIKey(entry.provider);
        if (!removed)
          throw new Error(`Remote could not remove ${entry.label}.`);
      },
    });
  }

  return (
    <section class="space-y-3 rounded-md border border-line bg-tint p-3">
      <div class="flex items-start gap-3">
        <div class="grid h-9 w-9 flex-none place-items-center rounded-md border border-line bg-tint text-ink-200">
          <ProviderIcon provider={entry.provider} class="h-5 w-5" />
        </div>
        <div class="min-w-0 flex-1">
          <div class="flex flex-wrap items-center gap-x-2.5 gap-y-1">
            <div class="text-[14px] font-semibold leading-5 text-ink-100">
              {paired ? entry.label : `${entry.label} authentication`}
            </div>
            {statusKind === "no-auth" ? (
              <span class="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-accent-green/10 px-2 py-0.5 text-[11px] font-medium leading-4 text-accent-green">
                No sign-in required
              </span>
            ) : statusKind === "authenticated" ? (
              <span class="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-accent-green/10 px-2 py-0.5 text-[11px] font-medium leading-4 text-accent-green">
                <Check class="h-3.5 w-3.5" /> Signed in
                {activeAccountCount !== undefined &&
                  ` · ${activeAccountCount} active`}
              </span>
            ) : statusKind === "external" ? (
              <span class="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium leading-4 text-ink-300">
                Provider-managed
              </span>
            ) : (
              <span class="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium leading-4 text-ink-300">
                Not configured
              </span>
            )}
          </div>
          {entry.authentication.instructions && (
            <div class="mt-1 text-[12px] leading-relaxed text-ink-300">
              <InstructionText text={entry.authentication.instructions} />
            </div>
          )}
        </div>
        {paired && !onAddCancelled && (
          <button
            type="button"
            aria-label={`Remove ${entry.label}`}
            title={`Remove ${entry.label}`}
            onClick={removePaired}
            disabled={busy || loginActive}
            class="grid h-8 w-8 flex-none place-items-center rounded text-ink-400 hover:bg-accent-red/[0.08] hover:text-accent-red disabled:opacity-50"
          >
            <Trash class="h-3.5 w-3.5" />
          </button>
        )}
      </div>

      {managed && !accountSwitching && (
        <div class="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={startLogin}
            disabled={busy || loginInteractionActive}
            class="btn btn-primary disabled:opacity-50"
          >
            {busy
              ? managedAPIKey
                ? "Updating..."
                : "Starting..."
              : loginInteractionActive
                ? "Login in progress"
                : entry.status.authenticated
                  ? `Refresh ${entry.label} login`
                  : `Sign in with ${entry.label}`}
          </button>
          {agentAuth.loading && (
            <Loader class="h-4 w-4 animate-spin text-ink-300" />
          )}
        </div>
      )}

      {accountSwitching && entry.status.accounts && (
        <AgentAccounts
          provider={entry.provider}
          providerLabel={entry.label}
          accounts={entry.status.accounts}
          authenticated={entry.status.authenticated}
          busy={busy}
          loginActive={loginActive}
          managedAPIKey={managedAPIKey}
          apiKeyCredentialLabel={apiKeyCredentialLabel}
          apiKeyCreateURL={entry.authentication.apiKey?.createUrl}
          apiKeyCreateLabel={entry.authentication.apiKey?.createLabel}
          initialLabel={onAddCancelled ? entry.pairing?.vendor : undefined}
          onCancel={onAddCancelled}
        />
      )}

      {managedDevice && loginActive && (
        <div class="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div class="text-[12px] text-ink-200">
            Open the link and enter this code:
          </div>
          <div class="grid gap-2 sm:grid-cols-[1fr_auto]">
            <div class="rounded border border-line bg-inset px-3 py-2 font-mono text-[18px] tracking-wide text-ink-50">
              {entry.status.login.userCode || "Waiting for code..."}
            </div>
            {entry.status.login.url && (
              <a
                href={entry.status.login.url}
                target="_blank"
                rel="noreferrer"
                class="inline-flex h-10 items-center justify-center gap-2 rounded bg-tint-strong px-3 text-[13px] font-medium text-ink-100 hover:bg-tint-active"
              >
                <ExternalLink class="h-4 w-4" /> Open
              </a>
            )}
          </div>
          {expiresAt && (
            <div class="text-[11px] text-ink-400">
              Code expires around {expiresAt}.
            </div>
          )}
        </div>
      )}

      {managedAPIKey && apiKeyFormOpen && (
        <div class="space-y-3 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div class="text-[12px] leading-relaxed text-ink-200">
            Paste your {apiKeyCredentialLabel}. Remote stores it privately and
            never displays it again.
          </div>
          {entry.authentication.apiKey?.createUrl && (
            <a
              href={entry.authentication.apiKey.createUrl}
              target="_blank"
              rel="noreferrer"
              class="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue hover:underline"
            >
              <ExternalLink class="h-3.5 w-3.5" />{" "}
              {entry.authentication.apiKey.createLabel}
            </a>
          )}
          <input
            type="password"
            value={apiKey}
            onInput={(event) => setAPIKey(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.isComposing) {
                event.preventDefault();
                void saveAPIKey();
              }
            }}
            placeholder={apiKeyCredentialLabel}
            aria-label={apiKeyCredentialLabel}
            autocomplete="off"
            autocapitalize="off"
            autocorrect="off"
            spellcheck={false}
            class="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100 placeholder:text-ink-300 focus:border-accent-blue focus:outline-none"
          />
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setAPIKey("");
                setAPIKeyFormOpen(false);
              }}
              class="h-10 rounded px-3 text-[13px] text-ink-200 hover:bg-tint-strong hover:text-ink-100"
            >
              Cancel
            </button>
            {entry.status.authenticated && (
              <button
                type="button"
                onClick={() => void deleteAPIKey()}
                disabled={busy}
                class="h-10 rounded px-3 text-[13px] text-accent-red hover:bg-accent-red/[0.08] disabled:opacity-50"
              >
                Remove API key
              </button>
            )}
            <button
              type="button"
              onClick={() => void saveAPIKey()}
              disabled={!apiKey.trim() || busy}
              class="btn btn-primary ml-auto disabled:opacity-50"
            >
              {busy
                ? "Saving..."
                : entry.status.authenticated
                  ? "Replace API key"
                  : "Save API key"}
            </button>
          </div>
        </div>
      )}

      {managedCode && loginActive && (
        <div class="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div class="text-[12px] text-ink-200">
            Open the link, sign in, then paste the authorization code here:
          </div>
          {entry.status.login.url && (
            <a
              href={entry.status.login.url}
              target="_blank"
              rel="noreferrer"
              class="block break-all rounded border border-line bg-inset px-2.5 py-2 font-mono text-[12px] text-accent-blue hover:underline"
            >
              <ExternalLink class="mr-1 inline h-3.5 w-3.5 align-[-2px]" />
              {entry.status.login.url}
            </a>
          )}
          <textarea
            ref={codeRef}
            value={code}
            onInput={(event) => setCode(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (
                event.key === "Enter" &&
                !event.shiftKey &&
                !event.isComposing
              ) {
                event.preventDefault();
                submitCode();
              }
            }}
            placeholder="Paste your code here"
            rows={2}
            autocomplete="off"
            autocapitalize="off"
            autocorrect="off"
            spellcheck={false}
            class="w-full resize-none rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100 placeholder:text-ink-300 focus:border-accent-blue focus:outline-none"
          />
          <div class="flex gap-2">
            <button
              type="button"
              onClick={cancelCode}
              class="h-10 rounded px-3 text-[13px] text-ink-200 hover:bg-tint-strong hover:text-ink-100"
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={submitCode}
              disabled={!code.trim() || busy}
              class="btn btn-primary flex-1 disabled:opacity-50"
            >
              {busy ? "Finishing..." : "Submit code"}
            </button>
          </div>
        </div>
      )}

      {error && (
        <div class="break-words rounded border border-accent-red/25 bg-accent-red/[0.08] px-2.5 py-2 text-[12px] text-accent-red">
          {error}
        </div>
      )}
    </section>
  );
}

function AgentAccounts({
  provider,
  providerLabel,
  accounts,
  authenticated,
  busy,
  loginActive,
  managedAPIKey,
  apiKeyCredentialLabel,
  apiKeyCreateURL,
  apiKeyCreateLabel,
  initialLabel,
  onCancel,
}: {
  provider: string;
  providerLabel: string;
  accounts: AgentAuthAccountsSnapshot;
  authenticated: boolean;
  busy: boolean;
  loginActive: boolean;
  managedAPIKey: boolean;
  apiKeyCredentialLabel: string;
  apiKeyCreateURL?: string;
  apiKeyCreateLabel?: string;
  /** Opens the form to add the first account under this label. */
  initialLabel?: string;
  /** Called when the form closes without saving. */
  onCancel?: () => void;
}) {
  const { agentAuth } = useAuthContext();
  const confirm = useConfirm();
  const [formOpen, setFormOpen] = useState(initialLabel !== undefined);
  const [label, setLabel] = useState(initialLabel ?? "");
  const [apiKey, setAPIKey] = useState("");
  const [editingAccountId, setEditingAccountId] = useState("");
  const previousCount = useRef(accounts.items.length);

  useEffect(() => {
    if (accounts.items.length > previousCount.current) {
      setFormOpen(false);
      setLabel("");
      setAPIKey("");
      setEditingAccountId("");
    }
    previousCount.current = accounts.items.length;
  }, [accounts.items.length]);

  async function addAccount() {
    const value = label.trim();
    if (!value || busy) return;
    if (managedAPIKey) {
      if (!apiKey.trim()) return;
      if (
        await agentAuth.saveAPIKey(
          provider,
          apiKey.trim(),
          value,
          editingAccountId || undefined,
        )
      ) {
        setFormOpen(false);
        setLabel("");
        setAPIKey("");
        setEditingAccountId("");
      }
      return;
    }
    await agentAuth.startAccountLogin(provider, value);
  }

  async function importCurrent() {
    const value = label.trim();
    if (!value || busy) return;
    if (await agentAuth.importAccount(provider, value)) {
      setFormOpen(false);
      setLabel("");
    }
  }

  function removeAccount(accountId: string, accountLabel: string) {
    void confirm({
      title: `Remove ${accountLabel}?`,
      description: `The saved ${providerLabel} tokens for this account will be deleted from Remote.`,
      message: (
        <>
          You will need to authenticate this account again before it can be
          selected.
        </>
      ),
      confirmLabel: "Remove account",
      pendingLabel: "Removing...",
      tone: "danger",
      action: async () => {
        const removed = await agentAuth.deleteAccount(provider, accountId);
        if (!removed) throw new Error("Remote could not remove this account.");
      },
    });
  }

  return (
    <div class="space-y-2 rounded border border-line bg-inset p-3">
      <div class="flex items-center justify-between gap-3">
        <div>
          <div class="flex items-center gap-2 text-[13px] font-semibold text-ink-100">
            <Users class="h-4 w-4" /> Saved accounts
          </div>
          <div class="mt-0.5 text-[11px] text-ink-400">
            Choose an account in each chat. Active is the default for chats
            without a pinned account.
          </div>
        </div>
        <button
          type="button"
          onClick={() => {
            if (formOpen) onCancel?.();
            setFormOpen(!formOpen);
            setLabel("");
            setAPIKey("");
            setEditingAccountId("");
          }}
          disabled={busy || loginActive}
          class="inline-flex h-8 items-center gap-1 rounded px-2 text-[12px] font-medium text-accent-blue hover:bg-tint-strong disabled:opacity-50"
        >
          <Plus class="h-3.5 w-3.5" /> Add account
        </button>
      </div>

      {accounts.items.length === 0 && !formOpen && (
        <div class="rounded border border-dashed border-line px-3 py-4 text-center text-[12px] text-ink-400">
          No {providerLabel} accounts have been saved yet.
        </div>
      )}

      {accounts.items.map((account) => (
        <div
          key={account.id}
          class="flex flex-wrap items-center gap-2 rounded border border-line bg-tint px-3 py-2"
        >
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <span class="truncate text-[13px] font-medium text-ink-100">
                {account.label}
              </span>
              {account.active && (
                <span class="rounded-full bg-accent-green/10 px-2 py-0.5 text-[10px] font-medium text-accent-green">
                  Active
                </span>
              )}
            </div>
            <div class="mt-0.5 truncate text-[11px] text-ink-400">
              {[account.email, account.planType].filter(Boolean).join(" · ") ||
                (managedAPIKey
                  ? "Saved API key"
                  : "Validated subscription account")}
            </div>
          </div>
          {!account.active && (
            <button
              type="button"
              onClick={() =>
                void agentAuth.activateAccount(provider, account.id)
              }
              disabled={busy || loginActive}
              class="h-8 rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100 hover:bg-tint-active disabled:opacity-50"
            >
              Switch
            </button>
          )}
          <button
            type="button"
            onClick={() => {
              if (!managedAPIKey) {
                void agentAuth.startAccountLogin(
                  provider,
                  account.label,
                  account.id,
                );
                return;
              }
              setLabel(account.label);
              setAPIKey("");
              setEditingAccountId(account.id);
              setFormOpen(true);
            }}
            disabled={busy || loginActive}
            class="h-8 rounded px-2 text-[12px] text-ink-300 hover:bg-tint-strong hover:text-ink-100 disabled:opacity-50"
          >
            Reconnect
          </button>
          {!account.active && (
            <button
              type="button"
              aria-label={`Remove ${account.label}`}
              onClick={() => removeAccount(account.id, account.label)}
              disabled={busy || loginActive}
              class="grid h-8 w-8 place-items-center rounded text-ink-400 hover:bg-accent-red/[0.08] hover:text-accent-red disabled:opacity-50"
            >
              <Trash class="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      ))}

      {formOpen && (
        <div class="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <label
            class="block text-[12px] font-medium text-ink-200"
            for={`${provider}-account-label`}
          >
            Account label
          </label>
          <input
            id={`${provider}-account-label`}
            value={label}
            maxLength={64}
            onInput={(event) => setLabel(event.currentTarget.value)}
            placeholder="Personal Pro"
            disabled={busy || loginActive}
            class="w-full rounded-md border border-line bg-inset px-3 py-2 text-[13px] text-ink-100 placeholder:text-ink-400 focus:border-accent-blue focus:outline-none"
          />
          {managedAPIKey && (
            <>
              {apiKeyCreateURL && (
                <a
                  href={apiKeyCreateURL}
                  target="_blank"
                  rel="noreferrer"
                  class="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue hover:underline"
                >
                  <ExternalLink class="h-3.5 w-3.5" />{" "}
                  {apiKeyCreateLabel || "Create API key"}
                </a>
              )}
              <input
                type="password"
                value={apiKey}
                onInput={(event) => setAPIKey(event.currentTarget.value)}
                placeholder={apiKeyCredentialLabel}
                aria-label={apiKeyCredentialLabel}
                autocomplete="off"
                autocapitalize="off"
                autocorrect="off"
                spellcheck={false}
                disabled={busy}
                class="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100 placeholder:text-ink-300 focus:border-accent-blue focus:outline-none"
              />
            </>
          )}
          <div class="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setFormOpen(false);
                setLabel("");
                setAPIKey("");
                setEditingAccountId("");
                onCancel?.();
              }}
              disabled={busy || loginActive}
              class="h-9 rounded px-3 text-[12px] text-ink-300 hover:bg-tint-strong disabled:opacity-50"
            >
              Cancel
            </button>
            {!managedAPIKey && authenticated && !accounts.activeAccountId && (
              <button
                type="button"
                onClick={() => void importCurrent()}
                disabled={!label.trim() || busy || loginActive}
                class="h-9 rounded px-3 text-[12px] font-medium text-ink-100 hover:bg-tint-strong disabled:opacity-50"
              >
                Save current login
              </button>
            )}
            <button
              type="button"
              onClick={() => void addAccount()}
              disabled={
                !label.trim() ||
                (managedAPIKey && !apiKey.trim()) ||
                busy ||
                loginActive
              }
              class="btn btn-primary ml-auto disabled:opacity-50"
            >
              {busy
                ? managedAPIKey
                  ? "Saving..."
                  : "Starting..."
                : managedAPIKey
                  ? editingAccountId
                    ? "Replace API key"
                    : "Save API key"
                  : "Authenticate new account"}
            </button>
          </div>
        </div>
      )}
    </div>
  );
}

function InstructionText({ text }: { text: string }) {
  return (
    <>
      {text.split(/(`[^`]+`)/).map((part, index) =>
        part.startsWith("`") && part.endsWith("`") ? (
          <span key={index} class="font-mono text-ink-100">
            {part.slice(1, -1)}
          </span>
        ) : (
          <Fragment key={index}>{part}</Fragment>
        ),
      )}
    </>
  );
}
