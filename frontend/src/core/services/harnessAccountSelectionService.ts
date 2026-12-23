import type {
  AgentAuthAccountsSnapshot,
  AgentAuthProvider,
} from "@/core/models/auth.ts";

export function accountsForProvider(
  authProviders: readonly AgentAuthProvider[],
  provider: string,
): AgentAuthAccountsSnapshot | undefined {
  return authProviders.find((entry) => entry.provider === provider)?.status
    .accounts;
}

export function resolveProviderAccountId(
  accounts: AgentAuthAccountsSnapshot | undefined,
  requestedAccountId: string,
): string {
  // A filtered snapshot must not silently replace a revoked selection.
  // Keep it until the user explicitly chooses an authorized account.
  if (requestedAccountId && accounts?.defaultAllowed !== undefined)
    return requestedAccountId;
  if (
    requestedAccountId &&
    accounts?.items.some((account) => account.id === requestedAccountId)
  ) {
    return requestedAccountId;
  }
  if (
    accounts?.activeAccountId &&
    accounts.items.some((account) => account.id === accounts.activeAccountId)
  ) {
    return accounts.activeAccountId;
  }
  return accounts?.items[0]?.id || "";
}

// Whether a model may run under this account. A filtered catalog lists exactly
// the accounts this member was granted; an unfiltered one allows any.
export function canUseAccount(
  accounts: AgentAuthAccountsSnapshot | undefined,
  accountId: string,
): boolean {
  if (accounts?.defaultAllowed === undefined) return true;
  return accountId
    ? accounts.items.some((item) => item.id === accountId)
    : accounts.defaultAllowed;
}

// Preserve a remembered account while provider status is still loading. Once
// the provider is known, reject an account from another provider (or one that
// was deleted) and use that provider's current default instead.
export function resolveRememberedAccountId(
  authProviders: readonly AgentAuthProvider[],
  provider: string,
  rememberedAccountId: string,
): string {
  const authProvider = authProviders.find(
    (entry) => entry.provider === provider,
  );
  if (!authProvider) return rememberedAccountId.trim();
  return resolveProviderAccountId(
    authProvider.status.accounts,
    rememberedAccountId,
  );
}
