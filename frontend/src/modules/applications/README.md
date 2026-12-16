# applications

Installs and manages applications: the marketplace releases an admin adds to the server. Covers the catalog, marketplace releases, the packages on this server, which applications are enabled for each project, and the UI extensions those applications contribute.

## State

Global and project controllers in [`useApplications.ts`](hooks/web/useApplications.web.ts) keep catalog, installation, and action status in hook state. The server persists installations. The workspace mounts [`MarketplaceContext`](state/memory/web/MarketplaceContext.web.tsx) for admins so the marketplace and the sidebar share release discovery and update counts. [`useApplicationInstallForm`](hooks/web/useApplicationInstallForm.web.ts) owns form input before install.

## Interfaces

Use `useGlobalApplications` for platform administration or `useProjectApplications` for a selected project. [`applicationsApi.ts`](transport/http/web/applicationsApi.web.ts) handles platform requests. [`projectApplicationsApi.ts`](transport/http/web/projectApplicationsApi.web.ts) handles project installations.

[User documentation](../../../../docs/02-user-guide/09-project-settings.md).

## Extension state and lifecycle

- [`useExtensions`](hooks/web/useExtensions.web.ts) starts the host when the signed-in workspace is enabled. [`extensionHost.ts`](state/memory/web/extensionHost.web.ts) fetches installed extensions through the applications API, loads each entry module and stylesheet, and calls the entry's default export or `activate` function. It syncs again when the tab becomes visible and drops registrations when an application disappears.
- [`extensionStore.ts`](state/memory/web/extensionStore.web.ts) holds slot contributions, drawer registrations, and application visibility in memory. [`useActiveProjectExtensions`](hooks/web/useActiveProjectExtensions.web.ts) updates the active project. Global contributions can appear across the workspace, while project contributions follow the active project.
- [`useExtensionContributions`](hooks/web/useExtensionContributions.web.ts) and [`useExtensionDrawers`](hooks/web/useExtensionDrawers.web.ts) expose the registry to Remote's UI. [`ExtensionSlot`](ui/web/ExtensionSlot.web.tsx) mounts a contribution in a host DOM node. The host also clears app-owned file openers and event handlers when an extension unloads.

## Extension interface

[`createExtensionApi`](state/memory/web/extensionApi.web.ts) gives each entry an application scoped [`ExtensionApi`](models/extension.ts). The interface includes API version and installation metadata, slot and drawer registration, buttons and popups, event subscriptions, view and asset URLs, file opening and opener registration, and calls to the application's backend through [`extensionBackend.ts`](transport/http/web/extensionBackend.web.ts).

For users, see [Files, terminal, and application editors](../../../../docs/02-user-guide/05-files-terminal-and-application-editors.md). For application authors, see the [extension API reference](../../../../docs/dev/installable-applications/06-extension-api.md) and [scoping and visibility](../../../../docs/dev/installable-applications/08-scoping-and-visibility.md).

See [Frontend guardrails](../../../../.development/guardrails/frontend/README.md) for layer rules.

## Registering a chat surface

Use `remote.ui.registerSurface(options)` in an app's frontend entry to add a pane to the Surfaces list. It accepts the same options as `registerDrawer`, including `when`, `order`, `icon`, and `mount`. The launcher assigns the keyboard letter. Register a pane once. Existing `registerDrawer` panes appear in both the launcher and the chat header.

```js
const dispose = remote.ui.registerSurface({
  id: "notes",
  title: "Notes",
  icon: notesSvg,
  when: ({ projectId }) => Boolean(projectId),
  mount: (body, context) => mountNotes(body, context.chatId),
});
```

Return a cleanup function from `mount` to release resources when the chat changes or the pane is removed. Call `dispose()` to unregister the pane. App installation scope and visibility rules also apply to surfaces.
