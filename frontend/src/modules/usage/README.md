# usage

Usage and cost reporting: tables, charts, drill-downs, model prices, and each harness's plan quota and limit resets.

## State

[`useUsageDashboard`](hooks/useUsageDashboard.web.ts) combines report range, summary, drill-down, and rebuild state for the mounted screen. Plan quota updates use a separate [in-memory subscription](state/planQuotaUpdates.web.ts). The server owns usage records and aggregated totals.

## Limit resets

Some plans save up resets that refill the usage limits early. [`limitResetStore`](state/limitResetStore.ts) holds each account's resets for the whole app and remembers, on this device, which ones were dismissed. `AccountLimitResets` shows them on an account's card under **Plan limits** and uses one after a confirmation. `LimitResetNotice` tells administrators about new ones in the sidebar. Resets are checked every hour, on the same schedule as updates (`usePeriodicUpdateCheck`), and when Settings → Usage opens. Remote can use only Codex resets today. A provider whose resets are used on its own site or app, such as Claude, shows its `limitResetGuide` from the sign-in catalog on each card, with a link. An account with resets or such a link gets a card even when its limits are unknown. [`limitResetService`](services/limitResetService.ts) holds the rules, such as using the reset that expires first. A retry in the confirmation repeats the same attempt ID, so it cannot use a second reset.

## Interfaces

Use `useUsageDashboard` for platform reports, [`useProjectUsage`](hooks/useProjectUsage.web.ts) for project totals, or [`usePlanQuota`](hooks/usePlanQuota.web.ts) for a harness account quota.

[User documentation](../../../../docs/02-user-guide/05-settings.md#usage).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
