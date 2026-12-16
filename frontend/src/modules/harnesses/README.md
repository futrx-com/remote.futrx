# harnesses

The agent harnesses Remote runs (Claude Code, Codex, and others): signing in to each provider, choosing accounts, and loading which models and options each harness supports.

## State

[`useHarnessAuthRegistry`](hooks/web/useHarnessAuthRegistry.web.ts) maintains provider snapshots and login action state. The auth provider mounts it and shares its result through the auth context. The shared capability catalog is consumed by the workspace and chat modules.

## Paired harnesses

A paired harness runs one CLI against another vendor's models, such as "MiniMax (Claude)" (Claude Code with MiniMax's models) or "MiniMax (Codex)". The catalog marks it with `pairing` (its CLI family and the vendor). Settings → Harnesses lists them on its **Model providers** tab, beside the **Built-in** harnesses ([`HarnessTabList`](ui/web/HarnessTabList.web.tsx)): a card for each vendor with a saved key, and an **Add provider** dialog ([`AddPairedProviderModal`](ui/web/AddPairedProviderModal.web.tsx)) that picks the CLI family, then a vendor that family has not added yet, then takes a label and the vendor's API key. [`pairedProviderForm`](services/web/pairedProviderForm.web.ts) holds the dialog's rules. The chat's agent picker lists a paired harness only once it has a saved key, and keeps the one a chat already uses ([`harnessAuthRegistryService.listedProviders`](../../core/services/harnessAuthRegistryService.ts)).

## Interfaces

The registry exposes managed login and account commands. [`harnessAuthApi.ts`](transport/http/web/harnessAuthApi.web.ts) implements server requests. Consumers read the mounted registry through the auth context.

[User documentation](../../../../docs/02-user-guide/10-global-settings-users-providers.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
