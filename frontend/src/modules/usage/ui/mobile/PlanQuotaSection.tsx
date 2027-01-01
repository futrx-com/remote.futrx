import { View } from "react-native";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import type {
  PlanQuotaAccount,
  PlanQuotaProvider,
  PlanQuotaWindow,
  QuotaTone,
} from "@/modules/usage/models/planQuota.ts";
import { AccountLimitResets } from "@/modules/usage/ui/mobile/AccountLimitResets.tsx";
import { usePlanQuota } from "@/modules/usage/hooks/usePlanQuota.ts";

const PLAN_QUOTA_TONE_TEXT_CLASSES: Record<QuotaTone, string> = {
  ok: "text-accent-blue",
  warn: "text-accent-orange",
  spent: "text-accent-red",
  unknown: "text-ink-400",
};
const PLAN_QUOTA_TONE_BAR_CLASSES: Record<QuotaTone, string> = {
  ok: "bg-accent-blue",
  warn: "bg-accent-orange",
  spent: "bg-accent-red",
  unknown: "bg-ink-400",
};

/** Plan limits: how much of each connected provider account's plan is left. */
export function PlanQuotaSection() {
  const { providers, loading } = usePlanQuota();
  if (!loading && providers.length === 0) return null;

  return (
    <Div className="gap-3">
      <View>
        <Span
          accessibilityRole="header"
          className="text-base font-semibold text-ink-50"
        >
          Plan limits
        </Span>
        <Span className="mt-1 text-[13px] text-ink-300">
          Limits reported by your connected subscription accounts.
        </Span>
      </View>
      {loading && providers.length === 0 ? (
        <Div className="flex items-center gap-2 text-xs text-ink-400">
          <Ico name="Loader" className="h-3.5 w-3.5" />
          <Span>Reading plan limits…</Span>
        </Div>
      ) : (
        <Div className="gap-3">
          {providers.flatMap((provider) =>
            provider.accounts.map((account) => (
              <AccountPlan
                key={`${provider.provider}:${account.id}`}
                account={account}
                provider={provider}
              />
            )),
          )}
        </Div>
      )}
    </Div>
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
    <Div className="min-w-0 rounded-lg border border-line bg-surface p-4">
      <Span className="mb-2 text-sm font-semibold text-ink-50">
        {provider.label}
      </Span>
      {!!account.label && (
        <Div className="flex flex-wrap items-center gap-x-2 gap-y-0.5">
          <Span className="text-xs font-medium text-ink-200">
            {account.label}
          </Span>
          {account.active && (
            <Span className="rounded-full bg-accent-green/10 px-2 py-0.5 text-[10px] font-medium text-accent-green">
              Active
            </Span>
          )}
          {!!account.detail && (
            <Span className="text-xs text-ink-300">{account.detail}</Span>
          )}
        </Div>
      )}
      {!!account.error && (
        <Span className="mt-1 text-[11px] text-accent-red">
          Couldn't read current limits: {account.error}
        </Span>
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
    </Div>
  );
}

/** One window: a bar when the provider reports a percentage, else its status. */
function WindowRow({ window }: { window: PlanQuotaWindow }) {
  const percent =
    window.barPercent == null
      ? null
      : Math.max(0, Math.min(100, window.barPercent));
  return (
    <Div className="mt-3">
      <Div className="flex items-baseline justify-between gap-2">
        <Span className="flex-1 text-[13px] text-ink-200">{window.label}</Span>
        <Span
          className={`text-xs font-medium tabular-nums ${PLAN_QUOTA_TONE_TEXT_CLASSES[window.tone]}`}
        >
          {window.value}
        </Span>
      </Div>
      {percent != null && (
        <Div
          accessibilityRole="progressbar"
          accessibilityLabel={window.label}
          accessibilityValue={{ min: 0, max: 100, now: percent }}
          className="mt-2 h-2 overflow-hidden rounded-full bg-tint-strong"
        >
          <Div
            className={`h-full rounded-full ${PLAN_QUOTA_TONE_BAR_CLASSES[window.tone]}`}
            style={{ width: `${percent}%` }}
          />
        </Div>
      )}
      {!!(window.reset || window.updated) && (
        <Span className="mt-0.5 text-[11px] text-ink-400">
          {[window.reset, window.updated].filter(Boolean).join(" · ")}
        </Span>
      )}
    </Div>
  );
}
