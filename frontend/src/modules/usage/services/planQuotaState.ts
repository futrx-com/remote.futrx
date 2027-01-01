import { providerDisplayLabel } from "@/modules/chat/constants/chat.ts";
import {
  PLAN_QUOTA_CURRENT_LOGIN_LABEL,
  PLAN_QUOTA_DEFAULT_PRESENTATION,
  PLAN_QUOTA_PRESENTATIONS,
} from "@/modules/usage/constants/planQuota.ts";
import type { AccountLimitResets } from "@/modules/usage/models/limitResets.ts";
import type { AccountQuota } from "@/modules/usage/models/agentQuota.ts";
import type {
  AgentAuthAccount,
  AgentAuthAccountsSnapshot,
  AgentAuthProvider,
} from "@/core/models/auth.ts";
import type {
  PlanQuotaAccount,
  PlanQuotaPresentation,
  PlanQuotaProvider,
  PlanQuotaWindow,
} from "@/modules/usage/models/planQuota.ts";
import {
  projectPlanQuotaWindow,
  type PlanQuotaClock,
} from "@/modules/usage/services/planQuotaWindowState.ts";

/**
 * Projects stored readings onto the provider accounts they describe, in the
 * order the Usage tab renders them and in each provider's own words.
 *
 * The agent-auth catalog owns accounts: which saved accounts a provider has,
 * what they are called, and which one is active. Each saved account that has
 * reported a window, or whose latest read failed, is listed in the catalog's
 * order. A chat without a pinned account runs on the active saved account, or
 * on the provider's current login while none is active, so the current
 * login's reading is listed only then. A removed account's reading belongs to
 * no one and is never shown.
 *
 * An account without a reading is still listed, with no windows, when its
 * limit resets are known or its provider says where to use them. Resets are for
 * administrators, so that covers every saved account, also one assigned to
 * someone else, whose reading the server keeps back.
 */
export function projectPlanQuota(
  quotas: readonly AccountQuota[],
  authProviders: readonly AgentAuthProvider[],
  clock: PlanQuotaClock,
  resets: readonly AccountLimitResets[] = [],
): PlanQuotaProvider[] {
  const readings = new Map<string, Map<string, AccountQuota>>();
  for (const quota of quotas) {
    const accounts =
      readings.get(quota.provider) ?? new Map<string, AccountQuota>();
    accounts.set(quota.accountId, quota);
    readings.set(quota.provider, accounts);
  }
  const catalogOrder = authProviders.map((entry) => entry.provider);
  const uncataloged = [...readings.keys()]
    .filter((provider) => !catalogOrder.includes(provider))
    .sort();

  return [...catalogOrder, ...uncataloged].flatMap((provider) => {
    const reported = readings.get(provider) ?? new Map<string, AccountQuota>();
    const entry = authProviders.find(
      (candidate) => candidate.provider === provider,
    );
    const presentation =
      PLAN_QUOTA_PRESENTATIONS[provider] ?? PLAN_QUOTA_DEFAULT_PRESENTATION;
    const accounts = projectProviderAccounts(
      reported,
      entry?.status.accounts,
      presentation,
      clock,
    );
    accounts.push(...resetOnlyAccounts(entry, resets, accounts));
    if (accounts.length === 0) return [];
    return [
      {
        provider,
        label: entry?.label || providerDisplayLabel(provider),
        accounts,
        limitResetGuide: entry?.limitResetGuide,
      },
    ];
  });
}

/** The provider's accounts that are not listed for their windows but have limit
 *  resets to show or a link to where they are used. */
function resetOnlyAccounts(
  entry: AgentAuthProvider | undefined,
  resets: readonly AccountLimitResets[],
  listed: readonly PlanQuotaAccount[],
): PlanQuotaAccount[] {
  if (!entry) return [];
  const { status } = entry;
  const snapshot = status.managedAccounts ?? status.accounts;
  const saved = snapshot?.items ?? [];
  const linked = Boolean(entry.limitResetGuide?.url);
  const shown = (id: string) =>
    !listed.some((account) => account.id === id) &&
    (linked ||
      resets.some(
        (reset) =>
          reset.provider === entry.provider && (reset.accountId ?? "") === id,
      ));
  const accounts = saved
    .filter((account) => shown(account.id))
    .map((account) => planAccount(account.id, account));
  const signedIn = status.managedAuthenticated ?? status.authenticated;
  const hostLogin =
    signedIn &&
    !snapshot?.activeAccountId &&
    entry.authentication.mode !== "managed-api-key";
  if (hostLogin && shown("")) {
    accounts.unshift({
      ...planAccount("", undefined),
      label: saved.length > 0 ? PLAN_QUOTA_CURRENT_LOGIN_LABEL : "",
    });
  }
  return accounts;
}

function projectProviderAccounts(
  reported: ReadonlyMap<string, AccountQuota>,
  snapshot: AgentAuthAccountsSnapshot | undefined,
  presentation: PlanQuotaPresentation,
  clock: PlanQuotaClock,
): PlanQuotaAccount[] {
  const saved = snapshot?.items ?? [];
  const accounts = saved.flatMap((account) =>
    projectAccount(reported.get(account.id), account, presentation, clock),
  );
  if (snapshot?.activeAccountId) return accounts;
  const currentLogin = projectAccount(
    reported.get(""),
    undefined,
    presentation,
    clock,
  ).map((plan) => ({
    ...plan,
    label: saved.length > 0 ? PLAN_QUOTA_CURRENT_LOGIN_LABEL : "",
  }));
  return [...currentLogin, ...accounts];
}

function projectAccount(
  quota: AccountQuota | undefined,
  account: AgentAuthAccount | undefined,
  presentation: PlanQuotaPresentation,
  clock: PlanQuotaClock,
): PlanQuotaAccount[] {
  if (!quota) return [];
  const windows = [
    projectPlanQuotaWindow("session", quota.session, presentation, clock),
    projectPlanQuotaWindow("weekly", quota.weekly, presentation, clock),
  ].filter((window): window is PlanQuotaWindow => window !== null);
  const error = quota.error ?? "";
  if (windows.length === 0 && !error) return [];
  return [{ ...planAccount(quota.accountId, account), error, windows }];
}

/** An account as its card names it, before any reading. */
function planAccount(
  id: string,
  account: AgentAuthAccount | undefined,
): PlanQuotaAccount {
  return {
    id,
    label: account?.label ?? "",
    detail: [account?.email, account?.planType].filter(Boolean).join(" · "),
    active: account?.active ?? false,
    error: "",
    windows: [],
  };
}
