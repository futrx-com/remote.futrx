# harnesses

The agent harnesses Remote runs (Claude Code, Codex, and others): signing in to each provider, choosing accounts, and loading which models and options each harness supports.

## State

[`useHarnessAuthRegistry`](hooks/useHarnessAuthRegistry.ts) maintains provider snapshots and login action state. After a code submission, a login with a `planPrompt` stays active. The web and mobile settings show the plans in order and submit the prompt ID and one-based plan number. The auth provider mounts the registry and shares its result through the auth context. The shared capability catalog is consumed by the workspace and chat modules.

## Paired harnesses

A paired harness runs one CLI against another vendor's models, such as "MiniMax (Claude)" (Claude Code with MiniMax's models) or "MiniMax (Codex)". The catalog marks it with `pairing` (its CLI family and the vendor). Settings → Harnesses lists them on its **Model providers** tab, beside the **Built-in** harnesses ([`HarnessTabList`](ui/web/HarnessTabList.tsx)): a card for each vendor with a saved key, and an **Add provider** dialog ([`AddPairedProviderModal`](ui/web/AddPairedProviderModal.tsx)) that picks the CLI family, then a vendor that family has not added yet, then takes a label and the vendor's API key. [`pairedProviderForm`](services/pairedProviderForm.web.ts) holds the dialog's rules. The chat's agent picker lists a paired harness only once it has a saved key, and keeps the one a chat already uses ([`harnessAuthRegistryService.listedProviders`](../../core/services/harnessAuthRegistryService.ts)).

## Run settings

`HarnessRunSettings` lists each provider with a saved account or key once.
It uses the administrator’s managed account list, independent of their own
assignments. A host login alone stays in **Built-in** until saved. The
`useRunSettings` hook loads fields when selected and keeps independent drafts
until saved, discarded or unmounted. The server decides which settings can
be edited globally. Empty overrides restore harness defaults.

## Interfaces

The registry exposes managed login and account commands. [`harnessAuthApi.ts`](transport/harnessAuthApi.ts) implements server requests. Consumers read the mounted registry through the auth context.

[User documentation](../../../../docs/02-user-guide/03-agents-and-accounts.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.
