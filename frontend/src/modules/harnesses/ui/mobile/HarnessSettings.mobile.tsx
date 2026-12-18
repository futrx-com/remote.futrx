import { usePairedProviderForm } from "@/modules/harnesses/hooks/usePairedProviderForm";
import type { PairedHarnessFamily } from "@/core/models/auth";
import { useState } from "react";
import { Linking, Text } from "react-native";
import { Button, Div, Ico, Input, Span } from "@/core/ui/mobile/Dom";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { useHarnessAuthRegistry as useRegistryPresentation } from "@/core/hooks/useHarnessAuthRegistry";
import type {
  AgentAuthProvider,
  HarnessAuthRegistryState,
} from "@/core/models/auth";
import { useHarnessAuthRegistry } from "@/modules/harnesses/hooks/useHarnessAuthRegistry";

const action =
  "min-h-9 justify-center rounded-md border border-line px-2.5 text-xs text-ink-100";

export function HarnessSettings({ admin }: { admin: boolean }) {
  const registry = useHarnessAuthRegistry(admin);
  const [paired, setPaired] = useState(false);
  const { harnessAuthRegistryService } = useRegistryPresentation();
  const builtIn = harnessAuthRegistryService.unpairedProviders(
    registry.providers,
  );
  const families = harnessAuthRegistryService.pairedFamilies(
    registry.providers,
  );
  const saved = families
    .flatMap(({ providers }) => providers)
    .filter((entry) => harnessAuthRegistryService.hasSavedLogin(entry));
  if (!admin)
    return (
      <SettingsPanel
        title="Harness authentication"
        icon="Bot"
        description="Harness authentication is managed by server administrators."
      />
    );
  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="border-b border-line px-4 py-3">
        <Span className="text-[14.5px] font-semibold text-ink-50">
          Harness authentication
        </Span>
        <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
          Configure each harness using its declared host-managed,
          project-external, or no-auth flow.
        </Span>
      </Div>
      <Div className="gap-3 p-3">
        {!!registry.error && (
          <Div accessibilityRole="alert" className="text-xs text-accent-red">
            {registry.error}
          </Div>
        )}
        {registry.loading && !registry.providers.length && (
          <Span className="p-4 text-center text-sm text-ink-300">
            Loading harness authentication
          </Span>
        )}
        {!!families.length && (
          <Div
            accessibilityRole="tablist"
            accessibilityLabel="Harnesses"
            className="inline-flex max-w-full gap-1 self-start rounded-lg bg-tint p-1"
          >
            {[
              { label: "Built-in", count: builtIn.length, active: !paired },
              { label: "Model providers", count: saved.length, active: paired },
            ].map(({ label, count, active }, index) => (
              <Button
                key={label}
                accessibilityRole="tab"
                accessibilityState={{ selected: active }}
                onClick={() => setPaired(index === 1)}
                className={`inline-flex items-center gap-2 rounded-md px-3 py-1.5 text-[13px] font-medium ${active ? "bg-tint-strong text-ink-50" : "text-ink-300"}`}
              >
                <Span>{label}</Span>
                <Span
                  className={`rounded-full px-1.5 text-[11px] leading-[18px] tabular-nums ${active ? "bg-tint-active text-ink-100" : "bg-tint text-ink-400"}`}
                >
                  {count}
                </Span>
              </Button>
            ))}
          </Div>
        )}
        <Div className="gap-3" style={{ display: paired ? "none" : "flex" }}>
          {builtIn.map((entry) => (
            <HarnessCard
              key={entry.provider}
              entry={entry}
              registry={registry}
            />
          ))}
        </Div>
        <Div className="gap-3" style={{ display: paired ? "flex" : "none" }}>
          <PairedProviders
            registry={registry}
            families={families}
            saved={saved}
          />
        </Div>
      </Div>
    </Div>
  );
}

function PairedProviders({
  families,
  saved,
  registry,
}: {
  families: PairedHarnessFamily[];
  saved: AgentAuthProvider[];
  registry: HarnessAuthRegistryState;
}) {
  const { pairedProviderForm } = usePairedProviderForm();
  const [adding, setAdding] = useState(false);
  const [familyId, selectFamily] = useState("");
  const [provider, selectProvider] = useState("");
  const [label, setLabel] = useState("");
  const [apiKey, setKey] = useState("");
  const [attempted, setAttempted] = useState(false);
  const family = families.find(
    (item) =>
      item.family === (familyId || pairedProviderForm.initialFamily(families)),
  );
  const entry = family?.providers.find((item) => item.provider === provider);
  const names = families.map(({ familyLabel }) => familyLabel).join(" or ");
  const allAdded = pairedProviderForm.allAdded(families);
  const busy = entry && registry.starting[entry.provider];
  function close() {
    setAdding(false);
    selectProvider("");
    setLabel("");
    setKey("");
    setAttempted(false);
  }
  return (
    <>
      <Div className="flex items-start gap-3 px-1">
        <Div className="min-w-0 flex-1">
          <Span className="text-xs leading-relaxed text-ink-300">{`Run ${names} with another provider’s models, using your API key. Each provider you add appears in the chat’s agent list, such as “MiniMax (Claude)”.`}</Span>
          {allAdded && (
            <Span className="mt-1 text-[11.5px] text-ink-400">
              Every provider is already added.
            </Span>
          )}
        </Div>
        <Button
          className={action}
          disabled={allAdded || adding}
          onClick={() => setAdding(true)}
        >
          Add provider
        </Button>
      </Div>
      {!saved.length && (
        <Div className="rounded border border-dashed border-line px-3 py-6 text-center text-xs text-ink-400">{`No providers added yet. Choose Add provider to run ${names} with another provider’s models.`}</Div>
      )}
      {saved.map((item) => (
        <HarnessCard key={item.provider} entry={item} registry={registry} />
      ))}
      {adding && (
        <SettingsPanel title="Add provider" icon="Plus">
          <Div className="gap-2 p-3">
            <Span className="text-xs uppercase tracking-[0.08em] text-ink-300">
              Run with
            </Span>
            <Div className="flex flex-wrap gap-2">
              {families.map((item) => (
                <Button
                  key={item.family}
                  className={`${action} ${item === family ? "bg-tint-strong" : ""}`}
                  disabled={busy}
                  onClick={() => {
                    selectFamily(item.family);
                    selectProvider("");
                    setLabel("");
                    setKey("");
                    setAttempted(false);
                  }}
                >
                  {item.familyLabel}
                </Button>
              ))}
            </Div>
            <Span className="text-xs uppercase tracking-[0.08em] text-ink-300">
              Provider
            </Span>
            <Div className="flex flex-wrap gap-2">
              {pairedProviderForm.addable(family).map((item) => (
                <Button
                  key={item.provider}
                  className={`${action} ${item === entry ? "bg-tint-strong" : ""}`}
                  disabled={busy}
                  onClick={() => {
                    setLabel(
                      pairedProviderForm.labelAfterPick(label, entry, item),
                    );
                    selectProvider(item.provider);
                    setKey("");
                    setAttempted(false);
                  }}
                >
                  {item.label}
                </Button>
              ))}
            </Div>
            {entry && (
              <>
                <Input
                  accessibilityLabel="Account label"
                  placeholder="Account label"
                  value={label}
                  onChangeText={setLabel}
                  className="min-h-10 rounded-md border border-line bg-inset text-sm text-ink-100"
                  style={{ paddingHorizontal: 10 }}
                />
                <Input
                  accessibilityLabel={pairedProviderForm.credentialLabel(entry)}
                  placeholder={pairedProviderForm.credentialLabel(entry)}
                  value={apiKey}
                  onChangeText={setKey}
                  secureTextEntry
                  autoCorrect={false}
                  autoCapitalize="none"
                  className="min-h-10 rounded-md border border-line bg-inset text-sm text-ink-100"
                  style={{ paddingHorizontal: 10 }}
                />
              </>
            )}
            {entry && attempted && !!registry.actionErrors[entry.provider] && (
              <Div
                accessibilityRole="alert"
                className="text-xs text-accent-red"
              >
                {registry.actionErrors[entry.provider]}
              </Div>
            )}
            <Div className="flex gap-2">
              <Button className={action} disabled={busy} onClick={close}>
                Cancel
              </Button>
              <Button
                className={`${action} bg-accent-blue text-on-accent`}
                disabled={
                  busy || !entry || !pairedProviderForm.canSubmit(label, apiKey)
                }
                onClick={() => {
                  if (!entry) return;
                  setAttempted(true);
                  void registry
                    .saveAPIKey(entry.provider, apiKey.trim(), label.trim())
                    .then((success) => {
                      if (success) close();
                    });
                }}
              >
                {busy ? "Adding…" : "Add provider"}
              </Button>
            </Div>
          </Div>
        </SettingsPanel>
      )}
    </>
  );
}

function HarnessCard({
  entry,
  registry,
}: {
  entry: AgentAuthProvider;
  registry: HarnessAuthRegistryState;
}) {
  const { provider, status, authentication } = entry;
  const { login } = status;
  const [credential, setCredential] = useState("");
  const [linkError, setLinkError] = useState("");
  const busy = registry.starting[provider] === true;
  const mode = authentication.mode;
  const keyMode = mode === "managed-api-key";
  const codeMode = mode === "managed-code";
  const deviceMode = mode === "managed-device";
  const requiresInput =
    (keyMode && !status.accounts) || (codeMode && login.awaitingCode);
  async function submit() {
    const value = credential.trim();
    if (!value) return;
    if (keyMode) {
      if (await registry.saveAPIKey(provider, value)) setCredential("");
    } else {
      await registry.submitCode(provider, value);
      setCredential("");
    }
  }
  function open(url: string) {
    if (!/^https?:\/\//i.test(url)) return;
    setLinkError("");
    void Linking.openURL(url).catch(() =>
      setLinkError("Could not open the sign-in page."),
    );
  }
  const { harnessAuthRegistryService } = useRegistryPresentation();
  const statusKind = harnessAuthRegistryService.statusKind(entry);
  const activeCount =
    status.accounts?.items.filter((account) => account.active).length ?? 0;
  const signedIn = statusKind === "authenticated";
  const positive = signedIn || statusKind === "no-auth";
  const title = entry.pairing ? entry.label : `${entry.label} authentication`;
  return (
    <Div className="gap-3 rounded-md border border-line bg-tint p-3">
      <Div className="flex items-start gap-3">
        <Div className="grid h-9 w-9 place-items-center rounded-md border border-line bg-tint text-ink-200">
          <Ico
            name={
              provider === "claude"
                ? "Claude"
                : provider === "codex"
                  ? "Codex"
                  : "Bot"
            }
            className="h-5 w-5"
          />
        </Div>
        <Div className="min-w-0 flex-1">
          <Div className="flex flex-wrap items-center gap-x-2.5 gap-y-1">
            <Span className="text-[14px] font-semibold leading-5 text-ink-100">
              {title}
            </Span>
            <Div
              className={`inline-flex items-center gap-1 rounded-full px-2 py-0.5 text-[11px] font-medium leading-4 ${positive ? "bg-accent-green/10 text-accent-green" : "bg-tint-strong text-ink-300"}`}
            >
              {signedIn && <Ico name="Check" className="h-3.5 w-3.5" />}
              <Span>
                {signedIn
                  ? `Signed in${activeCount ? ` · ${activeCount} active` : ""}`
                  : statusKind === "no-auth"
                    ? "No sign-in required"
                    : statusKind === "external"
                      ? "Provider-managed"
                      : "Not configured"}
              </Span>
            </Div>
          </Div>
          {!!authentication.instructions && (
            <Span className="mt-1 text-xs leading-relaxed text-ink-300">
              {authentication.instructions}
            </Span>
          )}
        </Div>
      </Div>
      {!!(
        registry.actionErrors[provider] ||
        login.error ||
        status.warning ||
        linkError
      ) && (
        <Div accessibilityRole="alert" className="text-xs text-accent-red">
          {registry.actionErrors[provider] ||
            login.error ||
            status.warning ||
            linkError}
        </Div>
      )}
      {status.accounts &&
        harnessAuthRegistryService.supportsSavedAccounts(entry) && (
          <SavedAccounts entry={entry} registry={registry} />
        )}
      {!login.active &&
        !harnessAuthRegistryService.supportsSavedAccounts(entry) &&
        (codeMode || deviceMode) && (
          <Button
            className={`${action} self-start`}
            disabled={busy}
            onClick={() =>
              void (codeMode
                ? registry.startCodeLogin(provider)
                : registry.startDeviceLogin(provider))
            }
          >
            {status.authenticated
              ? `Refresh ${entry.label} login`
              : `Sign in with ${entry.label}`}
          </Button>
        )}
      {!!login.url && login.active && (
        <Button
          className={`${action} self-start text-accent-blue`}
          onClick={() => open(login.url!)}
        >
          Open sign-in page
        </Button>
      )}
      {!!login.userCode && login.active && (
        <Text selectable className="font-mono text-lg text-ink-50">
          {login.userCode}
        </Text>
      )}
      {keyMode && !!authentication.apiKey?.createUrl && (
        <Button
          className="self-start text-xs text-accent-blue"
          onClick={() => open(authentication.apiKey!.createUrl)}
        >
          {authentication.apiKey.createLabel}
        </Button>
      )}
      {requiresInput && (
        <Div className="flex flex-wrap gap-2">
          <Input
            value={credential}
            onChangeText={setCredential}
            accessibilityLabel={keyMode ? "API key" : "Authorization code"}
            placeholder={
              keyMode
                ? authentication.apiKey?.credentialLabel || "API key"
                : "Authorization code"
            }
            secureTextEntry
            autoCorrect={false}
            autoCapitalize="none"
            className="min-h-10 min-w-[140px] flex-1 rounded-md border border-line-strong bg-canvas text-sm text-ink-100"
            style={{ paddingHorizontal: 10 }}
          />
          <Button
            className={action}
            disabled={busy || !credential.trim()}
            onClick={() => void submit()}
          >
            {keyMode ? "Save API key" : "Complete sign-in"}
          </Button>
        </Div>
      )}
      {login.active && codeMode && (
        <Button
          className={`${action} self-start`}
          disabled={busy}
          onClick={() => void registry.cancelCodeLogin(provider)}
        >
          Cancel
        </Button>
      )}
    </Div>
  );
}

function SavedAccounts({
  entry,
  registry,
}: {
  entry: AgentAuthProvider;
  registry: HarnessAuthRegistryState;
}) {
  const [form, showForm] = useState(false);
  const [label, setLabel] = useState("");
  const [apiKey, setKey] = useState("");
  const [editing, edit] = useState<string>();
  const [confirm, setConfirm] = useState<string>();
  const { provider, status, authentication } = entry;
  const blocked = registry.starting[provider] || status.login.active;
  const keyMode = authentication.mode === "managed-api-key";
  const accounts = status.accounts?.items ?? [];
  function reset() {
    showForm(false);
    setLabel("");
    setKey("");
    edit(undefined);
  }
  return (
    <Div className="gap-2 rounded border border-line bg-inset p-3">
      <Div className="flex items-center justify-between gap-3">
        <Div className="min-w-0 flex-1">
          <Div className="flex items-center gap-2 text-[13px] font-semibold text-ink-100">
            <Ico name="Users" className="h-4 w-4" />
            <Span>Saved accounts</Span>
          </Div>
          <Span className="mt-0.5 text-[11px] text-ink-400">
            Choose an account in each chat. Active is the default for chats
            without a pinned account.
          </Span>
        </Div>
        <Button
          className={action}
          disabled={blocked}
          onClick={() => {
            reset();
            showForm(!form);
          }}
        >
          Add account
        </Button>
      </Div>
      {!accounts.length && !form && (
        <Div className="rounded border border-dashed border-line px-3 py-4 text-center text-xs text-ink-400">{`No ${entry.label} accounts have been saved yet.`}</Div>
      )}
      {accounts.map((account) => (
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
                (keyMode ? "Saved API key" : "Validated subscription account")}
            </Span>
          </Div>
          {!account.active && (
            <Button
              className={action}
              disabled={blocked}
              onClick={() =>
                void registry.activateAccount(provider, account.id)
              }
            >
              Switch
            </Button>
          )}
          {keyMode && (
            <Button
              className={action}
              disabled={blocked}
              onClick={() => {
                reset();
                edit(account.id);
                setLabel(account.label);
                showForm(true);
              }}
            >
              Replace key
            </Button>
          )}
          <Button
            className={`${action} text-accent-red`}
            disabled={blocked}
            onClick={() => {
              if (confirm !== account.id) {
                setConfirm(account.id);
                return;
              }
              void registry
                .deleteAccount(provider, account.id)
                .then(() => setConfirm(undefined));
            }}
          >
            {confirm === account.id ? "Confirm remove" : "Remove"}
          </Button>
        </Div>
      ))}
      {form && (
        <Div className="gap-2">
          <Input
            value={label}
            onChangeText={setLabel}
            accessibilityLabel="Account label"
            placeholder="Account label"
            className="min-h-10 rounded-md border border-line bg-canvas text-[13px] text-ink-100"
            style={{ paddingHorizontal: 10 }}
          />
          {keyMode && (
            <Input
              value={apiKey}
              onChangeText={setKey}
              accessibilityLabel="API key"
              placeholder="API key"
              autoCorrect={false}
              autoCapitalize="none"
              secureTextEntry
              className="min-h-10 rounded-md border border-line bg-canvas text-[13px] text-ink-100"
              style={{ paddingHorizontal: 10 }}
            />
          )}
          <Div className="flex flex-wrap gap-2">
            <Button
              className={action}
              disabled={blocked || !label.trim() || (keyMode && !apiKey.trim())}
              onClick={() => {
                const action = keyMode
                  ? registry.saveAPIKey(
                      provider,
                      apiKey.trim(),
                      label.trim(),
                      editing,
                    )
                  : registry.startAccountLogin(provider, label.trim());
                void action.then((success) => {
                  if (success) reset();
                });
              }}
            >
              {keyMode ? "Save API key" : "Sign in to account"}
            </Button>
            {!keyMode && status.authenticated && (
              <Button
                className={action}
                disabled={blocked || !label.trim()}
                onClick={() =>
                  void registry
                    .importAccount(provider, label.trim())
                    .then((success) => {
                      if (success) reset();
                    })
                }
              >
                Save current login
              </Button>
            )}
            <Button className={action} onClick={reset}>
              Cancel
            </Button>
          </Div>
        </Div>
      )}
    </Div>
  );
}
