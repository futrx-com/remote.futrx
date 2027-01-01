import type { AgentAuthProvider, LimitResetGuide } from "@/core/models/auth.ts";
import { limitResetsApi } from "@/modules/usage/transport/limitResetsApi.ts";
import type {
  AccountLimitResets,
  LimitReset,
  LimitResetNotice,
  LimitResetOutcome,
  UseLimitResetRequest,
} from "@/modules/usage/models/limitResets.ts";

/** How limit resets are listed, described and used. */
class LimitResetService {
  list(fresh: boolean) {
    return limitResetsApi.list(fresh);
  }

  use(request: UseLimitResetRequest) {
    return limitResetsApi.use(request);
  }

  /** The resets of one account, or undefined when its provider has none to
   *  offer through Remote. An empty account ID is the current login. */
  forAccount(
    accounts: readonly AccountLimitResets[],
    provider: string,
    accountId: string,
  ): AccountLimitResets | undefined {
    return accounts.find(
      (entry) =>
        entry.provider === provider && (entry.accountId ?? "") === accountId,
    );
  }

  /** The reset to use first: the one that would expire first. Undefined when
   *  the provider only counts them, and then the provider chooses. */
  next(resets: AccountLimitResets): LimitReset | undefined {
    return [...(resets.items ?? [])].sort(
      (a, b) => (a.expiresAt ?? Infinity) - (b.expiresAt ?? Infinity),
    )[0];
  }

  /** Such as "2 limit resets available · first expires Jan 5". */
  summary(resets: AccountLimitResets, locale?: string): string {
    const { available } = resets;
    if (available === 0) return "No limit resets available";
    const count = `${available} limit ${available === 1 ? "reset" : "resets"} available`;
    const expiresAt = this.next(resets)?.expiresAt;
    if (!expiresAt) return count;
    const expires = available === 1 ? "expires" : "first expires";
    return `${count} · ${expires} ${this.day(expiresAt, locale)}`;
  }

  /** What using the next reset does, for the confirmation, and then what the
   *  provider's guide says about it. */
  consequence(
    resets: AccountLimitResets,
    guide?: LimitResetGuide,
    locale?: string,
  ): string {
    const next = this.next(resets);
    const name = next?.title ? `“${next.title}”` : "One reset";
    const expiry = next?.expiresAt
      ? `, which expires ${this.day(next.expiresAt, locale)},`
      : "";
    const left = resets.available - 1;
    const effect = `${name}${expiry} will refill this account's current usage limits now. ${left === 0 ? "No resets" : left === 1 ? "1 reset" : `${left} resets`} will be left.`;
    return guide ? `${effect} ${guide.note}` : effect;
  }

  /** Why an answer did not reset anything, or "" when the limits were reset. */
  refusal(outcome: LimitResetOutcome): string {
    switch (outcome) {
      case "nothingToReset":
        return "There is nothing to reset yet, so the reset was not used.";
      case "noCredit":
        return "This account has no resets left.";
      default:
        return "";
    }
  }

  /** The server's reason a reset failed, as a sentence for the dialog. */
  failure(error: unknown): string {
    const reason = error instanceof Error ? error.message.trim() : "";
    if (!reason) return "The reset failed.";
    return `${reason[0].toUpperCase()}${reason.slice(1)}${/[.!?]$/.test(reason) ? "" : "."}`;
  }

  /**
   * What the sidebar announces: each account with a reset nobody dismissed
   * here yet. Accounts come from the sign-in catalog, so a removed account's
   * last reading is never announced, nor the current login's while a saved
   * account is active, because chats do not use it then.
   */
  notice(
    accounts: readonly AccountLimitResets[],
    providers: readonly AgentAuthProvider[],
    dismissed: readonly string[],
    locale?: string,
  ): LimitResetNotice {
    const seen = new Set(dismissed);
    const notice: LimitResetNotice = { items: [], keys: [] };
    for (const { provider, label, status } of providers) {
      const saved = status.managedAccounts ?? status.accounts;
      const candidates = (saved?.items ?? []).map((account) => ({
        id: account.id,
        name: `${label} · ${account.label}`,
      }));
      if (!saved?.activeAccountId) candidates.push({ id: "", name: label });
      for (const { id, name } of candidates) {
        const resets = this.forAccount(accounts, provider, id);
        if (!resets || resets.available === 0) continue;
        const keys = this.keys(resets);
        notice.keys.push(...keys);
        if (keys.some((key) => !seen.has(key))) {
          notice.items.push({
            key: `${provider}/${id}`,
            account: name,
            summary: this.summary(resets, locale),
          });
        }
      }
    }
    return notice;
  }

  /** Identifies one decision to use a reset. */
  newAttemptId(): string {
    if (
      typeof crypto !== "undefined" &&
      typeof crypto.randomUUID === "function"
    ) {
      return crypto.randomUUID();
    }
    // Plain HTTP pages and the phone have no randomUUID.
    const part = () => Math.random().toString(36).slice(2);
    return `${Date.now().toString(36)}-${part()}-${part()}`;
  }

  /** Names each available reset, so a new one is told from a dismissed one.
   *  Resets the provider only counts are told apart by their position. */
  private keys(resets: AccountLimitResets): string[] {
    const account = `${resets.provider}/${resets.accountId ?? ""}`;
    if (resets.items?.length)
      return resets.items.map((item) => `${account}/${item.id}`);
    return Array.from(
      { length: resets.available },
      (_, index) => `${account}/#${index + 1}`,
    );
  }

  private day(seconds: number, locale?: string): string {
    return new Date(seconds * 1000).toLocaleDateString(locale, {
      month: "short",
      day: "numeric",
    });
  }
}

export const limitResetService = new LimitResetService();
