# audit

The audit log: loading, filtering, and paging the record of who changed what, shown under Settings → Audit.

## State

[`audit.ts`](state/memory/web/audit.web.ts) constructs the store and command service for a mounted log view. The store holds filters, records, paging, loading, and errors. The server owns the audit records.

## Interfaces

[`useAuditLog`](hooks/web/useAuditLog.web.ts) exposes the current view and commands to update filters and load more entries. [`auditApi.ts`](transport/http/web/auditApi.web.ts) sends the query to the server.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
