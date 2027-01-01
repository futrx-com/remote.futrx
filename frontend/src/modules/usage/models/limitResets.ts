/** One usage-limit reset saved up on a plan, in the provider's words. */
export interface LimitReset {
  id: string;
  title?: string;
  description?: string;
  /** Unix seconds. Absent when it does not expire. */
  expiresAt?: number;
}

/** The resets one provider account can use. */
export interface AccountLimitResets {
  provider: string;
  /** The saved account; absent for the provider's current login. */
  accountId?: string;
  available: number;
  /** Details of the available resets. The provider may name fewer than
   *  `available`, or none. */
  items?: LimitReset[];
}

export interface LimitResetsResponse {
  accounts: AccountLimitResets[];
}

/** One decision to use a reset. A retry repeats it with the same attempt ID,
 *  so a reset that did go through is not followed by a second one. */
export interface UseLimitResetRequest {
  provider: string;
  accountId: string;
  resetId?: string;
  attemptId: string;
}

/** The provider's answer: the limits were reset, this same attempt had already
 *  reset them, no limit needs it yet, or no reset is left. */
export type LimitResetOutcome =
  "reset" | "alreadyRedeemed" | "nothingToReset" | "noCredit";

export interface UseLimitResetResponse extends LimitResetsResponse {
  outcome: LimitResetOutcome;
}

/** One account in the sidebar's notice. */
export interface LimitResetNoticeItem {
  key: string;
  account: string;
  summary: string;
}

export interface LimitResetNotice {
  items: LimitResetNoticeItem[];
  /** Every reset there is now, which is what dismissing the notice hides. */
  keys: string[];
}

export interface LimitResetState {
  accounts: AccountLimitResets[];
  /** When the resets were last asked for, in Unix milliseconds. */
  checkedAt: number;
  dismissed: string[];
  /** Goes up after each attempt to use a reset, which may have changed the
   *  plan's limits. */
  attempts: number;
  load: (options?: { fresh?: boolean }) => Promise<void>;
  use: (request: UseLimitResetRequest) => Promise<LimitResetOutcome>;
  dismiss: (keys: string[]) => void;
}
