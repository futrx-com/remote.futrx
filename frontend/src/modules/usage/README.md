# usage

Usage and cost reporting: tables, charts, drill-downs, model prices, and each harness's plan quota.

## State

[`useUsageDashboard`](hooks/web/useUsageDashboard.web.ts) combines report range, summary, drill-down, and rebuild state for the mounted screen. Plan quota updates use a separate [in-memory subscription](state/memory/web/planQuotaUpdates.web.ts). The server owns usage records and aggregated totals.

## Interfaces

Use `useUsageDashboard` for platform reports, [`useProjectUsage`](hooks/web/useProjectUsage.web.ts) for project totals, or [`usePlanQuota`](hooks/web/usePlanQuota.web.ts) for a harness account quota.

[User documentation](../../../../docs/02-workspaces/10-usage-and-cost.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
