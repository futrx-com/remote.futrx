import { HarnessRunSettings } from "./HarnessRunSettings.tsx";
import { ProviderIcon } from "@/core/ui/mobile/ProviderIcon.tsx";
import { useHarnessAuthRegistry } from "@/core/hooks/useHarnessAuthRegistry.ts";
import type { JSX } from "react";
import { useEffect, useRef, useState } from "react";
import { Linking } from "react-native";
import type {
  AgentAuthAccountsSnapshot,
  AgentAuthProvider,
  PairedHarnessFamily,
} from "@/core/models/auth.ts";

import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { ACCOUNT_LABEL_MAX_LENGTH } from "@/modules/harnesses/constants/accounts.ts";
import { usePairedProviderForm } from "@/modules/harnesses/hooks/usePairedProviderForm.ts";
import { AddPairedProviderModal } from "@/modules/harnesses/ui/mobile/AddPairedProviderModal.tsx";
import {
  HarnessTabList,
  harnessTabIds,
  type HarnessTab,
} from "@/modules/harnesses/ui/mobile/HarnessTabList.tsx";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import {
  BTN,
  BTN_PRIMARY,
  BTN_SECONDARY,
} from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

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
      <Div className="flex items-center justify-center gap-2 py-8">
        <Ico name="Loader" className="h-4 w-4 text-ink-300" />
        <Span className="text-sm text-ink-300">
          Loading harness authentication
        </Span>
      </Div>
    );
  }

  if (agentAuth.error && providers.length === 0) {
    return (
      <Div className="rounded border border-accent-red/25 bg-accent-red/[0.08] px-3 py-2">
        <Span className="text-[12px] text-accent-red">{agentAuth.error}</Span>
      </Div>
    );
  }

  const builtIn = harnessAuthRegistryService
    .unpairedProviders(providers)
    .map((entry) => <AgentAuthSettings key={entry.provider} entry={entry} />);

  if (gateOnly) {
    return <Div className="space-y-3">{builtIn}</Div>;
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
// adds for Claude Code or Codex. Both panels stay mounted, so a half-typed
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
    <Div className="space-y-3">
      <HarnessTabList
        label="Harnesses"
        tabs={tabs}
        selected={tab}
        onSelect={setTab}
      />
      {tabs.map(({ id }) => {
        const ids = harnessTabIds(id);
        return (
          <Div
            key={id}
            nativeID={ids.panel}
            accessibilityLabel={ids.tab}
            className={`space-y-3 ${id !== tab ? "hidden" : ""}`}
          >
            {id === "built-in" ? (
              builtIn
            ) : id === "run-settings" ? (
              <HarnessRunSettings providers={configured} active={id === tab} />
            ) : (
              <PairedProvidersSettings families={families} saved={saved} />
            )}
          </Div>
        );
      })}
    </Div>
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
      <Div className="flex items-start gap-3 px-1">
        <Div className="min-w-0 flex-1">
          <Span className="text-[12px] leading-relaxed text-ink-300">
            Run {families.map((item) => item.familyLabel).join(" or ")} with
            another provider's models, using your API key. Each provider you add
            appears in the chat's agent list, such as "MiniMax (Claude)".
          </Span>
          {allAdded && (
            <Span className="mt-1 text-[11.5px] text-ink-400">
              Every provider is already added.
            </Span>
          )}
        </Div>
        <Button
          onClick={() => setAdding(true)}
          disabled={allAdded}
          className={`${BTN_SECONDARY} h-8 flex-none px-2.5 text-[12.5px]`}
        >
          <Ico name="Plus" className="h-3.5 w-3.5" />
          <Span>Add provider</Span>
        </Button>
      </Div>
      {saved.length === 0 && (
        <Div className="rounded border border-dashed border-line px-3 py-6">
          <Span className="text-center text-[12px] text-ink-400">
            No providers added yet. Choose Add provider to run{" "}
            {families.map((item) => item.familyLabel).join(" or ")} with another
            provider's models.
          </Span>
        </Div>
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
  // Without saved accounts, a subscription harness still runs on the host
  // login when it has one, so only a missing login reads "Not configured".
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
    <Div className="space-y-3 rounded-md border border-line bg-tint p-3">
      <Div className="flex items-start gap-3">
        <Div className="h-9 w-9 flex-none items-center justify-center rounded-md border border-line bg-tint text-ink-200">
          <ProviderIcon provider={entry.provider} className="h-5 w-5" />
        </Div>
        <Div className="min-w-0 flex-1">
          <Div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
            <Span className="text-[14px] font-semibold leading-5 text-ink-100">
              {paired ? entry.label : `${entry.label} authentication`}
            </Span>
            {statusKind === "no-auth" ? (
              <Span className="rounded-full bg-accent-green/10 px-2 py-0.5 text-[11px] font-medium leading-4 text-accent-green">
                No sign-in required
              </Span>
            ) : statusKind === "authenticated" ? (
              <Div className="inline-flex shrink-0 items-center gap-1 rounded-full bg-accent-green/10 px-2 py-0.5 text-[11px] font-medium leading-4 text-accent-green">
                <Ico name="Check" className="h-3.5 w-3.5" />
                <Span>
                  Signed in
                  {activeAccountCount ? ` · ${activeAccountCount} active` : ""}
                </Span>
              </Div>
            ) : statusKind === "external" ? (
              <Span className="rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium leading-4 text-ink-300">
                Provider-managed
              </Span>
            ) : (
              <Span className="rounded-full bg-tint-strong px-2 py-0.5 text-[11px] font-medium leading-4 text-ink-300">
                Not configured
              </Span>
            )}
          </Div>
          {!!entry.authentication.instructions && (
            <Span className="mt-1 text-[12px] leading-relaxed text-ink-300">
              {instructionParts(entry.authentication.instructions)}
            </Span>
          )}
        </Div>
        {paired && (
          <Button
            label={`Remove ${entry.label}`}
            onClick={removePaired}
            disabled={busy || loginActive}
            className="h-8 w-8 flex-none items-center justify-center rounded text-ink-400"
          >
            <Ico name="Trash" className="h-3.5 w-3.5" />
          </Button>
        )}
      </Div>

      {managed && !accountSwitching && (
        <Div className="flex flex-wrap items-center gap-2">
          <Button
            onClick={startLogin}
            disabled={busy || loginInteractionActive}
            className={BTN_PRIMARY}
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
          </Button>
          {agentAuth.loading && (
            <Ico name="Loader" className="h-4 w-4 text-ink-300" />
          )}
        </Div>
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
        <Div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <Span className="text-[12px] text-ink-200">
            Open the link and enter this code:
          </Span>
          <Div className="gap-2">
            <Div className="rounded border border-line bg-inset px-3 py-2">
              <Span className="font-mono text-[18px] tracking-wide text-ink-50">
                {entry.status.login.userCode || "Waiting for code..."}
              </Span>
            </Div>
            {!!entry.status.login.url && (
              <Button
                onClick={() => void Linking.openURL(entry.status.login.url!)}
                className="inline-flex h-10 items-center justify-center gap-2 rounded bg-tint-strong px-3 text-[13px] font-medium text-ink-100"
              >
                <Ico name="ExternalLink" className="h-4 w-4" />
                <Span>Open</Span>
              </Button>
            )}
          </Div>
          {!!expiresAt && (
            <Span className="text-[11px] text-ink-400">
              Code expires around {expiresAt}.
            </Span>
          )}
        </Div>
      )}

      {managedAPIKey && apiKeyFormOpen && (
        <Div className="space-y-3 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <Span className="text-[12px] leading-relaxed text-ink-200">
            Paste your {apiKeyCredentialLabel}. Remote stores it privately and
            never displays it again.
          </Span>
          {!!entry.authentication.apiKey?.createUrl && (
            <Button
              onClick={() =>
                void Linking.openURL(entry.authentication.apiKey!.createUrl!)
              }
              className="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue"
            >
              <Ico name="ExternalLink" className="h-3.5 w-3.5" />
              <Span>{entry.authentication.apiKey.createLabel}</Span>
            </Button>
          )}
          <Input
            secureTextEntry
            value={apiKey}
            onChangeText={setAPIKey}
            onSubmitEditing={() => void saveAPIKey()}
            placeholder={apiKeyCredentialLabel}
            accessibilityLabel={apiKeyCredentialLabel}
            autoComplete="off"
            autoCapitalize="none"
            autoCorrect={false}
            spellCheck={false}
            className="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100"
          />
          <Div className="flex flex-wrap items-center gap-2">
            <Button
              onClick={() => {
                setAPIKey("");
                setAPIKeyFormOpen(false);
              }}
              className="h-10 items-center justify-center rounded px-3 text-[13px] text-ink-200"
            >
              Cancel
            </Button>
            {entry.status.authenticated && (
              <Button
                onClick={() => void deleteAPIKey()}
                disabled={busy}
                className="h-10 items-center justify-center rounded px-3 text-[13px] text-accent-red"
              >
                Remove API key
              </Button>
            )}
            <Button
              onClick={() => void saveAPIKey()}
              disabled={!apiKey.trim() || busy}
              className={`${BTN_PRIMARY} ml-auto`}
            >
              {busy
                ? "Saving..."
                : entry.status.authenticated
                  ? "Replace API key"
                  : "Save API key"}
            </Button>
          </Div>
        </Div>
      )}

      {managedCode && loginActive && !awaitingCode && (
        <Div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <Span
            accessibilityLiveRegion="polite"
            className="text-[13px] font-medium text-ink-100"
          >
            {planPrompt
              ? "Choose a plan to finish signing in"
              : "Waiting for " + entry.label + "..."}
          </Span>
          {planPrompt?.plans.map((label, index) => (
            <Button
              key={index}
              disabled={busy}
              onClick={() =>
                void agentAuth.submitPlan(
                  entry.provider,
                  planPrompt.id,
                  index + 1,
                )
              }
              className="min-h-10 w-full justify-center rounded border border-line bg-inset px-3 py-2 text-left text-[13px] font-medium text-accent-blue"
            >
              {label}
            </Button>
          ))}
          <Button
            onClick={cancelCode}
            className="h-10 items-center justify-center rounded px-3 text-[13px] text-ink-200"
          >
            Cancel
          </Button>
        </Div>
      )}

      {managedCode && loginActive && awaitingCode && (
        <Div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <Span className="text-[12px] text-ink-200">
            Open the link, sign in, then paste the authorization code here:
          </Span>
          {!!entry.status.login.url && (
            <Button
              onClick={() => void Linking.openURL(entry.status.login.url!)}
              className="rounded border border-line bg-inset px-2.5 py-2"
            >
              <Div className="flex-row items-start gap-1">
                <Ico
                  name="ExternalLink"
                  className="mt-0.5 h-3.5 w-3.5 text-accent-blue"
                />
                <Span className="min-w-0 flex-1 font-mono text-[12px] text-accent-blue">
                  {entry.status.login.url}
                </Span>
              </Div>
            </Button>
          )}
          <Input
            value={code}
            onChangeText={setCode}
            placeholder="Paste your code here"
            multiline
            numberOfLines={2}
            autoComplete="off"
            autoCapitalize="none"
            autoCorrect={false}
            spellCheck={false}
            className="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100"
          />
          <Div className="flex gap-2">
            <Button
              onClick={cancelCode}
              className="h-10 items-center justify-center rounded px-3 text-[13px] text-ink-200"
            >
              Cancel
            </Button>
            <Button
              onClick={submitCode}
              disabled={!code.trim() || busy}
              className={`${BTN_PRIMARY} flex-1`}
            >
              {busy ? "Finishing..." : "Submit code"}
            </Button>
          </Div>
        </Div>
      )}

      {!!error && (
        <Div className="rounded border border-accent-red/25 bg-accent-red/[0.08] px-2.5 py-2">
          <Span className="text-[12px] text-accent-red">{error}</Span>
        </Div>
      )}
    </Div>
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
    <Div className="space-y-2 rounded border border-line bg-inset p-3">
      <Div className="flex items-center justify-between gap-3">
        <Div className="min-w-0 flex-1">
          <Div className="flex items-center gap-2">
            <Ico name="Users" className="h-4 w-4 text-ink-100" />
            <Span className="text-[13px] font-semibold text-ink-100">
              Saved accounts
            </Span>
          </Div>
          <Span className="mt-0.5 text-[11px] text-ink-400">
            Choose an account in each chat. Active is the default for chats
            without a pinned account.
          </Span>
        </Div>
        <Button
          onClick={() => {
            setFormOpen(!formOpen);
            setLabel("");
            setAPIKey("");
            setEditingAccountId("");
          }}
          disabled={busy || loginActive}
          className={`${BTN} h-8 flex-none px-2.5 text-[12.5px] text-ink-300`}
        >
          <Ico name="Plus" className="h-3.5 w-3.5" />
          <Span>Add account</Span>
        </Button>
      </Div>

      {accounts.items.length === 0 && !formOpen && (
        <Div className="rounded border border-dashed border-line px-3 py-4">
          <Span className="text-center text-[12px] text-ink-400">
            No {providerLabel} accounts have been saved yet.
          </Span>
          {authenticated && !managedAPIKey && (
            <Span className="mt-1 text-center text-[12px] text-ink-400">
              Chats use the current {providerLabel} login. Choose Add account,
              then Save current login, to keep it as a saved account.
            </Span>
          )}
        </Div>
      )}

      {accounts.items.map((account) => (
        <Div
          key={account.id}
          className="flex flex-wrap items-center gap-2 rounded border border-line bg-tint px-3 py-2"
        >
          <Div className="min-w-0 flex-1">
            <Div className="flex flex-wrap items-center gap-2">
              <Span className="truncate text-[13px] font-medium text-ink-100">
                {account.label}
              </Span>
              {account.active && (
                <Span className="rounded-full bg-accent-green/10 px-2 py-0.5 text-[10px] font-medium text-accent-green">
                  Active
                </Span>
              )}
            </Div>
            <Span className="mt-0.5 truncate text-[11px] text-ink-400">
              {[account.email, account.planType].filter(Boolean).join(" · ") ||
                (managedAPIKey
                  ? "Saved API key"
                  : "Validated subscription account")}
            </Span>
          </Div>
          {!account.active && (
            <Button
              onClick={() =>
                void agentAuth.activateAccount(provider, account.id)
              }
              disabled={busy || loginActive}
              className="h-8 items-center justify-center rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100"
            >
              Switch
            </Button>
          )}
          <Button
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
            className="h-8 items-center justify-center rounded px-2 text-[12px] text-ink-300"
          >
            Reconnect
          </Button>
          {!account.active && (
            <Button
              label={`Remove ${account.label}`}
              onClick={() => removeAccount(account.id, account.label)}
              disabled={busy || loginActive}
              className="h-8 w-8 items-center justify-center rounded text-ink-400"
            >
              <Ico name="Trash" className="h-3.5 w-3.5" />
            </Button>
          )}
        </Div>
      ))}

      {formOpen && (
        <Div className="space-y-2 rounded border border-accent-blue/25 bg-accent-blue/[0.08] p-3">
          <Span className="text-[12px] font-medium text-ink-200">
            Account label
          </Span>
          <Input
            value={label}
            maxLength={ACCOUNT_LABEL_MAX_LENGTH}
            onChangeText={setLabel}
            placeholder="Personal Pro"
            editable={!busy && !loginActive}
            className="w-full rounded-md border border-line bg-inset px-3 py-2 text-[13px] text-ink-100"
          />
          {managedAPIKey && (
            <>
              {!!apiKeyCreateURL && (
                <Button
                  onClick={() => void Linking.openURL(apiKeyCreateURL)}
                  className="inline-flex items-center gap-1.5 text-[12px] font-medium text-accent-blue"
                >
                  <Ico name="ExternalLink" className="h-3.5 w-3.5" />
                  <Span>{apiKeyCreateLabel || "Create API key"}</Span>
                </Button>
              )}
              <Input
                secureTextEntry
                value={apiKey}
                onChangeText={setAPIKey}
                placeholder={apiKeyCredentialLabel}
                accessibilityLabel={apiKeyCredentialLabel}
                autoComplete="off"
                autoCapitalize="none"
                autoCorrect={false}
                spellCheck={false}
                editable={!busy}
                className="w-full rounded-md border border-line bg-inset px-3 py-2.5 font-mono text-[13px] text-ink-100"
              />
            </>
          )}
          <Div className="flex flex-wrap items-center gap-2">
            <Button
              onClick={() => {
                setFormOpen(false);
                setLabel("");
                setAPIKey("");
                setEditingAccountId("");
              }}
              disabled={busy || loginActive}
              className="h-9 items-center justify-center rounded px-3 text-[12px] text-ink-300"
            >
              Cancel
            </Button>
            {!managedAPIKey && authenticated && !accounts.activeAccountId && (
              <Button
                onClick={() => void importCurrent()}
                disabled={!label.trim() || busy || loginActive}
                className="h-9 items-center justify-center rounded px-3 text-[12px] font-medium text-ink-100"
              >
                Save current login
              </Button>
            )}
            <Button
              onClick={() => void addAccount()}
              disabled={
                !label.trim() ||
                (managedAPIKey && !apiKey.trim()) ||
                busy ||
                loginActive
              }
              className={`${BTN_PRIMARY} ml-auto`}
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
            </Button>
          </Div>
        </Div>
      )}
    </Div>
  );
}

/** Backtick spans in an instruction render in monospace. Parts are returned as
 *  inline pieces so the surrounding text keeps flowing as one paragraph. */
function instructionParts(text: string) {
  return text.split(/(`[^`]+`)/).map((part, index) =>
    part.startsWith("`") && part.endsWith("`") ? (
      <Span key={index} className="font-mono text-ink-100">
        {part.slice(1, -1)}
      </Span>
    ) : (
      part
    ),
  );
}
