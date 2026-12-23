# Shared UI across web and mobile

Read this before you change a screen or a UI component. It explains the goal the frontend is moving toward, how the checks enforce it, and where the work stands, so you can continue without asking.

## The goal

Every screen and component should exist on every platform. The hand-written UI tree in [`.development/guardrails/frontend/ui/tree/`](../../.development/guardrails/frontend/ui/tree/) is the source of truth for this. An entry in the tree with no `platforms` field is shared, and the check requires a file for it on web and mobile. An entry carries `platforms` only when a platform really lacks the feature.

When asked to make something "shared", remove its `platforms` field from the tree, then write the missing platform files until `npm run check:ui` passes. A screen or component that is only on some platforms needs a reason. Do not add a `platforms` field to avoid writing a file.

## The rules in practice

- **The tree comes first.** Edit the tree only when the design changes. When the check fails and the design has not changed, fix the code. The full format is in [Frontend guardrails](../../.development/guardrails/frontend/README.md#ui-trees).
- **"Shared" means every platform has the component, not one file.** UI files live in `ui/web/`, `ui/mobile/` and `ui/desktop/` folders, and a file may not just re-export another platform's file. Hooks, services, models and constants are the shared layer. Put logic there and keep each platform's UI thin.
- **A file imports exactly the components its tree entry lists.** An extra component import fails the check, and so does a missing one. Mobile's `Dom.tsx`, `Ico.tsx` and `icons.tsx` do not count as components. `Controls.tsx` does count: import it only where the tree lists `Controls`. Elsewhere, import icons straight from `@/core/ui/mobile/icons` and the theme from `@/core/hooks/useMobileTheme.mobile`.
- **UI reaches services and state through hooks.** If a mobile component needs a service function, wrap it in a hook, as [`useSkillCommands`](../../frontend/src/modules/chat/hooks/useSkillCommands.ts) does. `npm run check:architecture` rejects the direct import.

## Adding a component to a platform

These steps apply to any platform. The examples use mobile.

1. Start from the file on a platform that already has the component, and read the tree entry for it. When no platform has it yet, add the tree entry first and write the new file from the tree.
2. Choose how to write it:
   - For markup-heavy settings screens, copy the existing file and swap the elements for the mobile `Div`, `Span`, `Button` and `Input` from [`core/ui/mobile/Dom.tsx`](../../frontend/src/core/ui/mobile/Dom.tsx), plus `Ico` for icons. Tailwind classes carry over. See `AccountSelection.tsx`, `AppUpdates.tsx` and `HarnessRunSettings.tsx`.
   - For interactive pieces such as the composer, use React Native's `View`, `Text`, `Pressable` and `TextInput` with the theme, as in `modules/chat/ui/mobile/composer/`.
3. Keep the rules in a shared hook, service or state file, and keep only the platform call in the suffixed file. [`useScrollFollow.ts`](../../frontend/src/modules/chat/hooks/useScrollFollow.ts) holds when a thread follows its newest message, and `useThreadScroll.web.ts` and `useThreadScroll.mobile.ts` only do the scrolling. [`appearanceThemeState.ts`](../../frontend/src/modules/settings/state/appearanceThemeState.ts) is shared and calls `appearanceThemeDisplay`, which each platform implements. A shared file imports the platform file without its suffix, and every platform must have one.
4. Mobile has no DOM. Anything that needs one (extension slots, drag and drop, `<select>`) is replaced: `ExtensionSlot` renders nothing, drop uses DOM listeners only when `Platform.OS === "web"`, and dropdowns become tap-to-select buttons or the shared `Select`.
5. Run the checks below.

## Checks

Run all of these from `frontend/` after you edit UI:

```sh
npm run check:ui
npm run check:architecture
npm run typecheck:mobile
npm run typecheck:web
npm run lint
npm test
```

`check:ui` covers web and mobile only. Desktop is skipped until the desktop app starts; then add `"desktop"` to `DEFAULT_PLATFORMS` in [`checkTree.ts`](../../.development/guardrails/frontend/ui/checkTree.ts).

## Seeing it in a browser

The mobile app has a web build that serves on port 8081 through a preview service. It serves the built `config/mobile/dist`, so it does not update itself. After a change, run these from `frontend/`:

```sh
EXPO_PUBLIC_REMOTE_URL=https://remote.example.com npm run build:mobile -- --platform web --clear
systemctl restart remote-mobile-preview-8081.service
```

The preview is at `https://<slug>--8081.dev.<installation-host>/`, where `<slug>` is the project slug. It redirects to sign-in, and it talks to the Remote server named in `EXPO_PUBLIC_REMOTE_URL`. Replace `https://remote.example.com` with your server. `/workspace/setup.sh` recreates the service after a container replacement.

## Where it stands

Both platforms pass `npm run check:ui` with these entries in the tree:

- **Shared:** every component in `modules.json` that used to be marked `["web", "desktop"]`, which includes the whole chat composer, `AppUpdates`, `AccountSelection` and `HarnessRunSettings`. The mobile composer lives in `modules/chat/ui/mobile/composer/` and is assembled by `core/layouts/chat/ChatComposer.mobile.tsx`.
- **Still platform-limited:** `ThreadHeader`, `WorkspaceActions` and `chat/screen` are `["web", "desktop"]`; mobile gets its chat through `workspace/Workspace` instead. Mobile-only entries are `Controls`, `Workspace`, `AppDrawer`, `ProjectTools`, `Transcript`, `FindResults`, `RunMotion`, `Welcome`, the auth `screen`, and nothing in the workspace sidebar. The sidebar is shared: `ChatRow`, `RowMenu`, `ChatStatusIndicators`, `ProjectGroup`, `SearchBar`, `FilterPanel` (with its `FilterSection`, `MultiSelectList`, `DateRangeControl` and `ActiveFilterChips`), `SidebarSearchResults`, `SearchResultRow`, `SidebarMessageResults`, `SidebarEmptyState`, `SidebarSkeleton`, `RecentChats`, `AccountMenu` and `UpdateNotice`. `Sidebar` is shared too. Both platforms import the same components, including `WorkspaceNavigationRail`: web and desktop draw the collapsed icon column, and mobile's file renders nothing because a phone's sidebar is a drawer with no collapsed state (the same way mobile's `ExtensionSlot` renders nothing).

## What is still platform-specific

Hooks, services, transport and state files with a `.web` or `.mobile` suffix are mostly real platform code: web push and service workers, the extension host, DOM-only features (find highlights, zoom, mermaid, drag), storage, app lifecycle, HTTP and websocket setup, and file download. Before you add a suffixed file, check whether the rules can live in a shared file with a small platform call beside it. Mobile login, workspace and chat-agent hooks already build on shared services and hooks; what remains in them is mobile-only, such as server connection, Apple sign-in and native storage.

## Known gaps

- Mobile `AppUpdates` takes an optional `onApplied` that refreshes the loaded extensions after an update, as web does through `useSyncExtensions`. Nothing passes it yet: the mobile updates screen has no access to the workspace's `refreshExtensions`.
- The mobile composer's drop and slash-command code has typechecked but has not been tried on a device or in a browser. Test it before relying on it.
- Run settings on mobile show choices as buttons rather than a dropdown.
