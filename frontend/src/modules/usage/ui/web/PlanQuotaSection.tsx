import type {
  PlanQuotaAccount,
  PlanQuotaProvider,
  PlanQuotaWindow,
  QuotaTone,
} from "@/modules/usage/models/planQuota.ts";
import { AccountLimitResets } from "@/modules/usage/ui/web/AccountLimitResets.tsx";
import { usePlanQuota } from "@/modules/usage/hooks/usePlanQuota.ts";
import { Loader } from "@/core/ui/web/icons.tsx";

const PLAN_QUOTA_TONE_TEXT_CLASSES: Record<QuotaTone, string> = {
  ok: "text-accent-blue",
  warn: "text-accent-orange",
  spent: "text-accent-red",
  unknown: "text-ink-400",
};

/**
 * Plan limits: how much of each supported provider account's plan is left.
 *
 * It sits above the ledger because the two answer different questions. The
 * ledger below counts the tokens this platform spent and can prove.
 * This is a rolling subscription window the vendor owns, spent from everywhere
 * the account is used — the operator's laptop included — which is why it can
 * move while the ledger does not.
 *
 * The server asks each provider for its accounts' current limits, using the
 * provider's CLI or plan API. A plan belongs to one provider account, so one with
 * several saved accounts lists each account under its own label. Each card also
 * shows the limit resets saved up on that plan.
 */
export function PlanQuotaSection() {
  const { providers, loading } = usePlanQuota();
  if (!loading && providers.length === 0) return null;

  return (
    <section className="space-y-3">
      <header>
        <h2 className="text-base font-semibold text-ink-50">Plan limits</h2>
        <p className="mt-1 text-[13px] text-ink-300">
          Limits reported by your connected subscription accounts.
        </p>
      </header>
      <div>
        {loading && providers.length === 0 ? (
          <div className="flex items-center gap-2 text-[12px] text-ink-400">
            <Loader className="w-3.5 h-3.5 animate-spin" /> Reading plan limits…
          </div>
        ) : (
          <ul className="grid gap-3">
            {providers.flatMap((provider) =>
              provider.accounts.map((account) => (
                <AccountPlan
                  key={`${provider.provider}:${account.id}`}
                  account={account}
                  provider={provider}
                />
              )),
            )}
          </ul>
        )}
      </div>
    </section>
  );
}

function AccountPlan({
  account,
  provider,
}: {
  account: PlanQuotaAccount;
  provider: PlanQuotaProvider;
}) {
  return (
    <li className="min-w-0 rounded-lg border border-line bg-surface p-4">
      <h3 className="mb-2 text-sm font-semibold text-ink-50">
        {provider.label}
      </h3>
      {account.label && (
        <div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
          <span className="truncate text-[12px] font-medium text-ink-200">
            {account.label}
          </span>
          {account.active && (
            <span className="rounded-full bg-accent-green/10 px-2 py-0.5 text-[10px] font-medium text-accent-green">
              Active
            </span>
          )}
          {account.detail && (
            <span className="break-all text-xs text-ink-300">
              {account.detail}
            </span>
          )}
        </div>
      )}
      {account.error && (
        <p className="mt-1 text-[11px] text-accent-red">
          Couldn't read current limits: {account.error}
        </p>
      )}
      {account.windows.map((window) => (
        <WindowRow key={window.kind} window={window} />
      ))}
      <AccountLimitResets
        provider={provider.provider}
        accountId={account.id}
        name={
          account.id
            ? `${provider.label} · ${account.label}`
            : `the current ${provider.label} login`
        }
        guide={provider.limitResetGuide}
      />
    </li>
  );
}

/**
 * One window, in the words of the provider's own CLI.
 *
 * A window with a percentage gets a bar. One with only a status gets the word
 * and nothing else — a status-only reading drawn at zero would read as "none
 * of your plan is used", which is a claim the provider never made.
 */
function WindowRow({ window }: { window: PlanQuotaWindow }) {
  const toneClass = PLAN_QUOTA_TONE_TEXT_CLASSES[window.tone];
  return (
    <div className="mt-3 first:mt-0">
      <div className="flex items-baseline justify-between gap-2">
        <span className="text-[13px] text-ink-200">{window.label}</span>
        <span className={`text-[12px] font-medium tabular-nums ${toneClass}`}>
          {window.value}
        </span>
      </div>
      {window.barPercent != null && (
        <div
          className="mt-2 h-2 overflow-hidden rounded-full bg-tint-strong"
          role="progressbar"
          aria-label={window.label}
          aria-valuemin={0}
          aria-valuemax={100}
          aria-valuenow={Math.max(0, Math.min(100, window.barPercent))}
          aria-valuetext={window.value}
        >
          <div
            className={`h-full rounded-full bg-current ${toneClass}`}
            style={{
              width: `${Math.max(0, Math.min(100, window.barPercent))}%`,
            }}
          />
        </div>
      )}
      {(window.reset || window.updated) && (
        <p className="mt-0.5 text-[11px] text-ink-400">
          {window.reset && (
            <span title={window.resetIn || undefined}>{window.reset}</span>
          )}
          {window.reset && window.updated && " · "}
          {window.updated}
        </p>
      )}
    </div>
  );
}
