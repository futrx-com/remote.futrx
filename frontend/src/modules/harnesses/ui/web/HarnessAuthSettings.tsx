import { HarnessRunSettings } from "./HarnessRunSettings.tsx";
import { ProviderIcon } from "@/core/ui/web/ProviderIcon.tsx";
import { useHarnessAuthRegistry } from "@/core/hooks/useHarnessAuthRegistry.ts";
import { Fragment, type JSX } from "react";
import { useEffect, useRef, useState } from "react";
import type {
  AgentAuthAccountsSnapshot,
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";

import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { ACCOUNT_LABEL_MAX_LENGTH } from "@/modules/harnesses/constants/accounts.ts";
import { usePairedProviderForm } from "@/modules/harnesses/hooks/usePairedProviderForm.ts";
import { AddPairedProviderModal } from "@/modules/harnesses/ui/web/AddPairedProviderModal.tsx";
import {
  HarnessTabList,
  harnessTabIds,
  type HarnessTab,
} from "@/modules/harnesses/ui/web/HarnessTabList.tsx";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import {
  Check,
  ExternalLink,
  Loader,
  Plus,
  Trash,
  Users,
} from "@/core/ui/web/icons.tsx";

export function HarnessAuthSettingsList({
  gateOnly = false,
}: {
  gateOnly?: boolean;
}) {
  const { agentAuth } = useAuthContext();
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const managed = agentAuth.providers.map((entry) => {
    const accounts = entry.status.managedAccounts;
    return accounts
      ? {
          ...entry,
          status: {
            ...entry.status,
            accounts,
            authenticated:
              entry.status.managedAuthenticated ||
              entry.status.authenticated ||
              accounts.items.length > 0,
          },
        }
      : entry;
  });
  const providers = gateOnly
    ? managed.filter((entry) => entry.authentication.satisfiesAccessGate)
    : managed;
  const families = gateOnly
    ? []
    : harnessAuthRegistryService.pairedFamilies(providers);

  if (agentAuth.loading && providers.length === 0) {
    return (
      <div className="flex items-center justify-center gap-2 py-8 text-sm text-ink-300">
        <Loader className="h-4 w-4 animate-spin" /> Loading harness
        authentication
      </div>
    );
  }

  if (agentAuth.error && providers.length === 0) {
    return (
      <div className="rounded border border-accent-red/25 bg-accent-red/[0.08] px-3 py-2 text-[12px] text-accent-red">
        {agentAuth.error}
      </div>
    );
  }

  const builtIn = harnessAuthRegistryService
    .unpairedProviders(providers)
    .map((entry) => <AgentAuthSettings key={entry.provider} entry={entry} />);

  if (gateOnly) {
    return <div className="space-y-3">{builtIn}</div>;
  }
  // Use the server's saved accounts, including those assigned to other users.
  // A host login can still be waiting for import in the Built-in tab.
  return (
    <HarnessSettingsTabs
      builtIn={builtIn}
      families={families}
      configured={providers.filter(
        (entry) => entry.status.accounts?.items.length,
      )}
    />
  );
}

type HarnessSettingsTab = "built-in" | "model-providers" | "run-settings";

// The harnesses Remote ships with, and the model providers an administrator
// adds for Claude Code or Codex. All panels stay mounted, so a half-typed
// key or sign-in code survives a switch to the other tab.
function HarnessSettingsTabs({
  builtIn,
  configured,
  families,
}: {
  builtIn: JSX.Element[];
  configured: AgentAuthProvider[];
  families: PairedHarnessFamily[];
}) {
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const [tab, setTab] = useState<HarnessSettingsTab>("built-in");
  const saved = families
    .flatMap((item) => item.providers)
    .filter((entry) => harnessAuthRegistryService.hasSavedLogin(entry));
  const tabs: HarnessTab<HarnessSettingsTab>[] = [
    { id: "built-in", label: "Built-in", count: builtIn.length },
    ...(families.length
      ? [
          {
            id: "model-providers" as const,
            label: "Model providers",
            count: saved.length,
          },
        ]
      : []),
    { id: "run-settings", label: "Run settings", count: configured.length },
  ];

  return (
    <div className="space-y-3">
      <HarnessTabList
        label="Harnesses"
        tabs={tabs}
        selected={tab}
        onSelect={setTab}
      />
      {tabs.map(({ id }) => {
        const ids = harnessTabIds(id);
        return (
          <div
            key={id}
            id={ids.panel}
            role="tabpanel"
            aria-labelledby={ids.tab}
            hidden={id !== tab}
            className="space-y-3"
          >
            {id === "built-in" ? (
              builtIn
            ) : id === "run-settings" ? (
              <HarnessRunSettings providers={configured} active={id === tab} />
            ) : (
              <PairedProvidersSettings families={families} saved={saved} />
            )}
          </div>
        );
      })}
    </div>
  );
}

// Claude Code or Codex run against another provider's models with the
// user's API key: a card for each provider with a saved key, which chats
// list as "MiniMax (Claude)", and a dialog to add one: pick the CLI, then the
// provider.
function PairedProvidersSettings({
  families,
  saved,
}: {
  families: PairedHarnessFamily[];
  saved: AgentAuthProvider[];
}) {
  const { pairedProviderForm } = usePairedProviderForm();
  const [adding, setAdding] = useState(false);
  const allAdded = pairedProviderForm.allAdded(families);

  return (
    <>
      <div className="flex items-start gap-3 px-1">
        <div className="min-w-0 flex-1">
          <div className="text-[12px] leading-relaxed text-ink-300">
            Run {families.map((item) => item.familyLabel).join(" or ")} with
            another provider's models, using your API key. Each provider you add
            appears in the chat's agent list, such as "MiniMax (Claude)".
          </div>
          {allAdded && (
            <div
              id="paired-providers-all-added"
              className="mt-1 text-[11.5px] text-ink-400"
            >
              Every provider is already added.
            </div>
          )}
        </div>
        <button
          type="button"
          onClick={() => setAdding(true)}
          disabled={allAdded}
          aria-describedby={allAdded ? "paired-providers-all-added" : undefined}
          title={allAdded ? "Every provider is already added" : undefined}
          className="btn btn-secondary btn-sm flex-none"
        >
          <Plus className="h-3.5 w-3.5" /> Add provider
        </button>
      </div>
      {saved.length === 0 && (
        <div className="rounded border border-dashed border-line px-3 py-6 text-center text-[12px] text-ink-400">
          No providers added yet. Choose Add provider to run{" "}
          {families.map((item) => item.familyLabel).join(" or ")} with another
          provider's models.
        </div>
      )}
      {saved.map((entry) => (
        <AgentAuthSettings key={entry.provider} entry={entry} paired />
      ))}
      {adding && (
        <AddPairedProviderModal
          families={families}
          onClose={() => setAdding(false)}
        />
      )}
    </>
  );
}

function AgentAuthSettings({
  entry,
  paired = false,
}: {
  entry: AgentAuthProvider;
  /** A paired harness, such as "MiniMax (Claude)": named by its label and
   *  removable with all its keys. */
  paired?: boolean;
}) {
  const { harnessAuthRegistryService } = useHarnessAuthRegistry();
  const confirm = useConfirm();

  const { agentAuth } = useAuthContext();
  const [code, setCode] = useState("");
  const [apiKey, setAPIKey] = useState("");
  const [apiKeyFormOpen, setAPIKeyFormOpen] = useState(false);
  const codeRef = useRef<HTMLTextAreaElement>(null);
  const loginActive = entry.status.login.active;
  const { awaitingCode, planPrompt } = entry.status.login;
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
  // A host login can be saved here before it is assigned in Users.
  const statusKind =
    accountSwitching &&
    accounts?.length === 0 &&
    (managedAPIKey || !entry.status.authenticated)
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
    if (managedCode && loginActive && awaitingCode) {
      setTimeout(() => codeRef.current?.focus(), 50);
    }
  }, [managedCode, loginActive, awaitingCode]);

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
    if (!value || busy) return;
    setCode("");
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
    <section className="space-y-3 rounded-md border border-line bg-tint p-3">
      <div className="flex items-start gap-3">
        <div className="grid h-9 w-9 flex-none place-items-center rounded-md border border-line bg-tint text-ink-200">
          <ProviderIcon provider={entry.provider} className="h-5 w-5" />
        </div>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
            <div className="text-[14px] font-semibold leading-5 text-ink-100">
              {paired ? entry.label : `${entry.label} authentication`}
            </div>
            {statusKind === "no-auth" ? (
              <span className="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-accent-green/10 px-2 py-0.5 text-[11px] font-medium leading-4 text-accent-green">
                No sign-in required
              </span>
            ) : statusKind === "authenticated" ? (
              <span className="inline-flex shrink-0 items-center gap-1 whitespace-nowrap rounded-full bg-accent-green/10 px-2 py-0.5 text-[11px] font-medium leading-4 text-accent-green">
                <Check className="h-3.5 w-3.5" /> Signed in
                {!!activeAccountCount && ` · ${activeAccountCount} active`}
              </span>
            ) : statusKind === "external" ? (
              <span className="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium leading-4 text-ink-300">
                Provider-managed
              </span>
            ) : (
              <span className="inline-flex shrink-0 items-center whitespace-nowrap rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium leading-4 text-ink-300">
                Not configured
              </span>
            )}
          </div>
          {entry.authentication.instructions && (
            <div className="mt-1 text-[12px] leading-relaxed text-ink-300">
              <InstructionText text={entry.authentication.instructions} />
            </div>
          )}
        </div>
        {paired && (
          <button
            type="button"
            aria-label={`Remove ${entry.label}`}
            title={`Remove ${entry.label}`}
            onClick={removePaired}
            disabled={busy || loginActive}
            className="grid h-8 w-8 flex-none place-items-center rounded text-ink-400 hover:bg-accent-red/[0.08] hover:text-accent-red disabled:opacity-50"
          >
            <Trash className="h-3.5 w-3.5" />
          </button>
        )}
      </div>

      {managed && !accountSwitching && (
        <div className="flex flex-wrap items-center gap-2">
          <button
            type="button"
            onClick={startLogin}
            disabled={busy || loginInteractionActive}
            className="btn btn-primary disabled:opacity-50"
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
            <Loader className="h-4 w-4 animate-spin text-ink-300" />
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
        />
      )}

      {managedDevice && loginActive && (
        <div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div className="text-[12px] text-ink-200">
            Open the link and enter this code:
          </div>
          <div className="grid gap-2 sm:grid-cols-[1fr_auto]">
            <div className="rounded border border-line bg-inset px-3 py-2 font-mono text-[18px] tracking-wide text-ink-50">
              {entry.status.login.userCode || "Waiting for code..."}
            </div>
            {entry.status.login.url && (
              <a
                href={entry.status.login.url}
                target="_blank"
                rel="noreferrer"
                className="inline-flex h-10 items-center justify-center gap-2 rounded bg-tint-strong px-3 text-[13px] font-medium text-ink-100 hover:bg-tint-active"
              >
                <ExternalLink className="h-4 w-4" /> Open
              </a>
            )}
          </div>
          {expiresAt && (
            <div className="text-[11px] text-ink-400">
              Code expires around {expiresAt}.
            </div>
          )}
        </div>
      )}

      {managedAPIKey && apiKeyFormOpen && (
        <div className="space-y-3 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div className="text-[12px] leading-relaxed text-ink-200">
            Paste your {apiKeyCredentialLabel}. Remote stores it privately and
            never displays it again.
          </div>
          {entry.authentication.apiKey?.createUrl && (
            <a
              href={entry.authentication.apiKey.createUrl}
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue hover:underline"
            >
              <ExternalLink className="h-3.5 w-3.5" />{" "}
              {entry.authentication.apiKey.createLabel}
            </a>
          )}
          <input
            type="password"
            value={apiKey}
            onInput={(event) => setAPIKey(event.currentTarget.value)}
            onKeyDown={(event) => {
              if (event.key === "Enter" && !event.nativeEvent.isComposing) {
                event.preventDefault();
                void saveAPIKey();
              }
            }}
            placeholder={apiKeyCredentialLabel}
            aria-label={apiKeyCredentialLabel}
            autoComplete="off"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            className="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100 placeholder:text-ink-300 focus:border-accent-blue focus:outline-none"
          />
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setAPIKey("");
                setAPIKeyFormOpen(false);
              }}
              className="h-10 rounded px-3 text-[13px] text-ink-200 hover:bg-tint-strong hover:text-ink-100"
            >
              Cancel
            </button>
            {entry.status.authenticated && (
              <button
                type="button"
                onClick={() => void deleteAPIKey()}
                disabled={busy}
                className="h-10 rounded px-3 text-[13px] text-accent-red hover:bg-accent-red/[0.08] disabled:opacity-50"
              >
                Remove API key
              </button>
            )}
            <button
              type="button"
              onClick={() => void saveAPIKey()}
              disabled={!apiKey.trim() || busy}
              className="btn btn-primary ml-auto disabled:opacity-50"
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

      {managedCode && loginActive && !awaitingCode && (
        <div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div role="status" className="text-[13px] font-medium text-ink-100">
            {planPrompt
              ? "Choose a plan to finish signing in"
              : "Waiting for " + entry.label + "..."}
          </div>
          {planPrompt?.plans.map((label, index) => (
            <button
              key={index}
              type="button"
              disabled={busy}
              onClick={() =>
                void agentAuth.submitPlan(
                  entry.provider,
                  planPrompt.id,
                  index + 1,
                )
              }
              className="block min-h-10 w-full break-words rounded border border-line bg-inset px-3 py-2 text-left text-[13px] font-medium text-accent-blue hover:bg-tint-strong disabled:opacity-50"
            >
              {label}
            </button>
          ))}
          <button
            type="button"
            onClick={cancelCode}
            className="h-10 rounded px-3 text-[13px] text-ink-200 hover:bg-tint-strong hover:text-ink-100"
          >
            Cancel
          </button>
        </div>
      )}

      {managedCode && loginActive && awaitingCode && (
        <div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <div className="text-[12px] text-ink-200">
            Open the link, sign in, then paste the authorization code here:
          </div>
          {entry.status.login.url && (
            <a
              href={entry.status.login.url}
              target="_blank"
              rel="noreferrer"
              className="block break-all rounded border border-line bg-inset px-2.5 py-2 font-mono text-[12px] text-accent-blue hover:underline"
            >
              <ExternalLink className="mr-1 inline h-3.5 w-3.5 align-[-2px]" />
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
                !event.nativeEvent.isComposing
              ) {
                event.preventDefault();
                submitCode();
              }
            }}
            placeholder="Paste your code here"
            rows={2}
            autoComplete="off"
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            className="w-full resize-none rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100 placeholder:text-ink-300 focus:border-accent-blue focus:outline-none"
          />
          <div className="flex gap-2">
            <button
              type="button"
              onClick={cancelCode}
              className="h-10 rounded px-3 text-[13px] text-ink-200 hover:bg-tint-strong hover:text-ink-100"
            >
              Cancel
            </button>
            <button
              type="button"
              onClick={submitCode}
              disabled={!code.trim() || busy}
              className="btn btn-primary flex-1 disabled:opacity-50"
            >
              {busy ? "Finishing..." : "Submit code"}
            </button>
          </div>
        </div>
      )}

      {error && (
        <div className="break-words rounded border border-accent-red/25 bg-accent-red/[0.08] px-2.5 py-2 text-[12px] text-accent-red">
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
}) {
  const { agentAuth } = useAuthContext();
  const confirm = useConfirm();
  const [formOpen, setFormOpen] = useState(false);
  const [label, setLabel] = useState("");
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
    <div className="space-y-2 rounded border border-line bg-inset p-3">
      <div className="flex items-center justify-between gap-3">
        <div>
          <div className="flex items-center gap-2 text-[13px] font-semibold text-ink-100">
            <Users className="h-4 w-4" /> Saved accounts
          </div>
          <div className="mt-0.5 text-[11px] text-ink-400">
            Assign accounts in Settings → Users before using them in chats. The
            active account is the default for its assigned user.
          </div>
        </div>
        <button
          type="button"
          onClick={() => {
            setFormOpen(!formOpen);
            setLabel("");
            setAPIKey("");
            setEditingAccountId("");
          }}
          disabled={busy || loginActive}
          className="btn btn-ghost btn-sm flex-none"
        >
          <Plus className="h-3.5 w-3.5" /> Add account
        </button>
      </div>

      {accounts.items.length === 0 && !formOpen && (
        <div className="rounded border border-dashed border-line px-3 py-4 text-center text-[12px] text-ink-400">
          No {providerLabel} accounts have been saved yet.
          {authenticated && !managedAPIKey && (
            <div className="mt-1">
              To use the current {providerLabel} login, choose Add account, then
              Save current login and assign it in Settings → Users.
            </div>
          )}
        </div>
      )}

      {accounts.items.map((account) => (
        <div
          key={account.id}
          className="flex flex-wrap items-center gap-2 rounded border border-line bg-tint px-3 py-2"
        >
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <span className="truncate text-[13px] font-medium text-ink-100">
                {account.label}
              </span>
              {account.active && (
                <span className="rounded-full bg-accent-green/10 px-2 py-0.5 text-[10px] font-medium text-accent-green">
                  Active
                </span>
              )}
            </div>
            <div className="mt-0.5 truncate text-[11px] text-ink-400">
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
              className="h-8 rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100 hover:bg-tint-active disabled:opacity-50"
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
            className="h-8 rounded px-2 text-[12px] text-ink-300 hover:bg-tint-strong hover:text-ink-100 disabled:opacity-50"
          >
            Reconnect
          </button>
          {!account.active && (
            <button
              type="button"
              aria-label={`Remove ${account.label}`}
              onClick={() => removeAccount(account.id, account.label)}
              disabled={busy || loginActive}
              className="grid h-8 w-8 place-items-center rounded text-ink-400 hover:bg-accent-red/[0.08] hover:text-accent-red disabled:opacity-50"
            >
              <Trash className="h-3.5 w-3.5" />
            </button>
          )}
        </div>
      ))}

      {formOpen && (
        <div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <label
            className="block text-[12px] font-medium text-ink-200"
            htmlFor={`${provider}-account-label`}
          >
            Account label
          </label>
          <input
            id={`${provider}-account-label`}
            value={label}
            maxLength={ACCOUNT_LABEL_MAX_LENGTH}
            onInput={(event) => setLabel(event.currentTarget.value)}
            placeholder="Personal Pro"
            disabled={busy || loginActive}
            className="w-full rounded-md border border-line bg-inset px-3 py-2 text-[13px] text-ink-100 placeholder:text-ink-400 focus:border-accent-blue focus:outline-none"
          />
          {managedAPIKey && (
            <>
              {apiKeyCreateURL && (
                <a
                  href={apiKeyCreateURL}
                  target="_blank"
                  rel="noreferrer"
                  className="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue hover:underline"
                >
                  <ExternalLink className="h-3.5 w-3.5" />{" "}
                  {apiKeyCreateLabel || "Create API key"}
                </a>
              )}
              <input
                type="password"
                value={apiKey}
                onInput={(event) => setAPIKey(event.currentTarget.value)}
                placeholder={apiKeyCredentialLabel}
                aria-label={apiKeyCredentialLabel}
                autoComplete="off"
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                disabled={busy}
                className="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100 placeholder:text-ink-300 focus:border-accent-blue focus:outline-none"
              />
            </>
          )}
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => {
                setFormOpen(false);
                setLabel("");
                setAPIKey("");
                setEditingAccountId("");
              }}
              disabled={busy || loginActive}
              className="h-9 rounded px-3 text-[12px] text-ink-300 hover:bg-tint-strong disabled:opacity-50"
            >
              Cancel
            </button>
            {!managedAPIKey && authenticated && !accounts.activeAccountId && (
              <button
                type="button"
                onClick={() => void importCurrent()}
                disabled={!label.trim() || busy || loginActive}
                className="h-9 rounded px-3 text-[12px] font-medium text-ink-100 hover:bg-tint-strong disabled:opacity-50"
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
              className="btn btn-primary ml-auto disabled:opacity-50"
            >
              {busy
                ? managedAPIKey
                  ? "Saving..."
                  : "Starting..."
                : managedAPIKey
                  ? editingAccountId
                    ? "Reconnect account"
                    : "Save account"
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
          <span key={index} className="font-mono text-ink-100">
            {part.slice(1, -1)}
          </span>
        ) : (
          <Fragment key={index}>{part}</Fragment>
        ),
      )}
    </>
  );
}
