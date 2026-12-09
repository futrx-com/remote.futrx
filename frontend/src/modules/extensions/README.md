# extensions

Loads UI contributed by installed applications and renders it in Remote's workspace.

## State and lifecycle

- [`useExtensions`](hooks/useExtensions.ts) starts the host when the signed-in workspace is enabled. [`extensionHost.ts`](state/memory/extensionHost.ts) fetches installed extensions through the applications API, loads each entry module and stylesheet, and calls the entry's default export or `activate` function. It syncs again when the tab becomes visible and drops registrations when an application disappears.
- [`extensionStore.ts`](state/memory/extensionStore.ts) holds slot contributions, drawer registrations, and application visibility in memory. [`useActiveProjectExtensions`](hooks/useActiveProjectExtensions.ts) updates the active project. Global contributions can appear across the workspace, while project contributions follow the active project.
- [`useExtensionContributions`](hooks/useExtensionContributions.ts) and [`useExtensionDrawers`](hooks/useExtensionDrawers.ts) expose the registry to Remote's UI. [`ExtensionSlot`](ui/ExtensionSlot.tsx) mounts a contribution in a host DOM node. The host also clears app-owned file openers and event handlers when an extension unloads.

## Application interface

[`createExtensionApi`](state/memory/extensionApi.ts) gives each entry an application scoped [`ExtensionApi`](models/extension.ts). The interface includes API version and installation metadata, slot and drawer registration, buttons and popups, event subscriptions, view and asset URLs, file opening and opener registration, and calls to the application's backend through [`extensionBackend.ts`](transport/http/extensionBackend.ts).

For users, see [Files, terminal, and application editors](../../../../docs/02-user-guide/05-files-terminal-and-application-editors.md). For application authors, see the [extension API reference](../../../../docs/dev/installable-applications/06-extension-api.md) and [scoping and visibility](../../../../docs/dev/installable-applications/08-scoping-and-visibility.md).

Layer rules are in [the frontend README](../../README.md#inside-a-module).
