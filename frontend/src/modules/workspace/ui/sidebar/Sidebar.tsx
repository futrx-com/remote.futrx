import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import type { ChatSearchHit } from "@/core/models/conversationSearch.ts";
import type { MessageSearch } from "@/modules/chat/hooks/useMessageSearch.ts";
import { SidebarMessageResults } from "@/modules/workspace/ui/sidebar/SidebarMessageResults.tsx";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { WorkspaceSidebarModel } from "@/modules/workspace/models/workspace.ts";
import { useId, useRef, useState } from "preact/hooks";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useProjectDragReorder } from "@/modules/workspace/hooks/useProjectDragReorder.ts";
import { ProjectGroup } from "@/modules/workspace/ui/sidebar/ProjectGroup.tsx";
import {
  SidebarEmptyState,
  SidebarNoMatches,
} from "@/modules/workspace/ui/sidebar/SidebarEmptyState.tsx";
import { SidebarSkeleton } from "@/modules/workspace/ui/sidebar/SidebarSkeleton.tsx";
import { SearchBar } from "@/modules/workspace/ui/search/SearchBar.tsx";
import { SearchResultRow } from "@/modules/workspace/ui/search/SearchResultRow.tsx";
import { UpdateNotice } from "@/modules/workspace/ui/sidebar/UpdateNotice.tsx";
import { AccountMenu } from "@/modules/workspace/ui/sidebar/AccountMenu.tsx";
import type { RowMenuItem } from "@/modules/workspace/ui/sidebar/RowMenu.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/ExtensionSlot.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import {
  ChevronRight,
  Compose,
  PanelLeft,
  Plus,
  Search,
  X,
} from "@/core/ui/icons.tsx";
import {
  SidebarNav,
  type SidebarDestination,
} from "@/modules/workspace/ui/sidebar/SidebarNav.tsx";
import { WorkspaceNavigationRail } from "@/modules/workspace/ui/sidebar/WorkspaceNavigationRail.tsx";
import { RecentChats } from "@/modules/workspace/ui/sidebar/RecentChats.tsx";

const ghostIconClass =
  "pressable h-8 w-8 flex-none grid place-items-center rounded-lg text-ink-300 max-md:h-11 max-md:w-11 " +
  "hover:bg-tint-strong hover:text-ink-50";

export function Sidebar({
  open,
  destinations,
  onToggleSidebar,
  model,
  loading,
  search,
  collapsed,
  sidebarCollapsed,
  activeChatId,
  account,
  onClose,
  onNewProject,
  onNewChatInProject,
  onToggleProject,
  onSelectChat,
  messageSearch,
  chatTitle,
  onOpenMessage,
  onDeleteChat,
  onToggleChatUnread,
  onForkChat,
  onRenameChat,
  onReorderProjects,
  onOpenProjectContainers,
  updateTag,
  appUpdates,
  appUpdatesKey,
  dismissedNotice,
  onDismissNotice,
  onOpenApplications,
  onOpenUpdates,
  accountItems,
  onNewChat,
}: {
  open: boolean;
  destinations: SidebarDestination[];
  onToggleSidebar: () => void;
  model: WorkspaceSidebarModel;
  /** The first workspace snapshot has not landed yet. */
  loading: boolean;
  search: WorkspaceSearch;
  collapsed: Record<string, boolean>;
  sidebarCollapsed: boolean;
  activeChatId: string | null;
  account?: { email: string; authenticated: boolean };
  onClose: () => void;
  onNewProject: () => void;
  onNewChatInProject: (projectId?: string) => void;
  onToggleProject: (projectId: string) => void;
  onSelectChat: (chatId: string) => void;
  /** Messages matching the search query, across every chat. */
  messageSearch: MessageSearch;
  chatTitle: (chatId: string) => string;
  onOpenMessage: (hit: ChatSearchHit) => void;
  onDeleteChat: (chat: ChatMeta, event: Event) => void;
  onToggleChatUnread: (chat: ChatMeta, event: Event) => void;
  onForkChat: (chat: ChatMeta, event: Event) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
  onReorderProjects: (projectIds: string[]) => void;
  onOpenProjectContainers: (projectId: string) => void;
  updateTag: string | null;
  appUpdates?: number;
  /** Which application versions are waiting; a new one reopens the card. */
  appUpdatesKey: string;
  dismissedNotice: string | null;
  onDismissNotice: (notice: string) => void;
  onOpenApplications?: () => void;
  onOpenUpdates: () => void;
  accountItems: RowMenuItem[];
  /** Starts a chat in whichever project the user is working in. */
  onNewChat: () => void;
}) {
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  const sidebarWidth = sidebarCollapsed
    ? "md:w-11 md:border-e-0 md:ps-11"
    : "md:w-[292px]";
  const expandedOnly = sidebarCollapsed ? "md:hidden" : "";
  const searching = search.isSearching;
  const results = search.outcome.hits;
  const [searchRequested, setSearchRequested] = useState(false);
  const searchButtonRef = useRef<HTMLButtonElement>(null);
  // A search already narrowing the list keeps its field on screen.
  const searchShown = searchRequested || searching;

  function closeSearch() {
    search.clearAll();
    setSearchRequested(false);
    searchButtonRef.current?.focus();
  }

  const releaseNotice = `release:${updateTag}`;
  const appsNotice = `apps:${appUpdatesKey}`;
  // Reordering edits the project order, which only has meaning in the tree.
  const canReorderProjects = !searching && model.visibleProjects.length > 1;
  const drag = useProjectDragReorder({
    projectIds: model.visibleProjects.map((node) => node.project.id),
    enabled: canReorderProjects,
    onReorder: onReorderProjects,
  });

  const [projectsExpanded, setProjectsExpanded] = useState(true);
  const projectsListId = useId();

  return (
    <>
      <div
        class={`md:hidden fixed inset-0 z-30 bg-black/50 transition-opacity duration-200
                ${open ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"}`}
        onClick={onClose}
      />
      <aside
        data-open={open ? "true" : "false"}
        data-collapsed={sidebarCollapsed ? "true" : "false"}
        class={`codex-sidebar drawer-panel mobile-sheet safe-top fixed md:relative z-40 inset-y-0 left-0 w-[min(88vw,340px)] ${sidebarWidth}
                ${open ? "translate-x-0" : "-translate-x-full"} md:translate-x-0
                bg-sidebar flex flex-col shadow-modal md:shadow-none
                transition-[width,transform] duration-200 ease-out`}
      >
        {sidebarCollapsed && (
          <WorkspaceNavigationRail
            destinations={destinations}
            onExpand={onToggleSidebar}
            account={
              account?.authenticated && (
                <AccountMenu
                  email={account.email}
                  items={accountItems}
                  compact
                />
              )
            }
          />
        )}
        <header class={`flex-none px-3 pt-3 ${expandedOnly}`}>
          <div class="flex min-h-9 items-center gap-1">
            <div class="flex min-w-0 flex-1 items-center gap-2.5 ps-2.5">
              <img
                src="/brand-mark.png"
                alt=""
                aria-hidden="true"
                class="h-6 w-6 flex-none"
              />
              <span class="truncate text-base font-semibold text-ink-50">
                Remote
              </span>
            </div>
            <ExtensionSlot name={EXTENSION_SLOTS.sidebarHeaderActions} />
            <button
              ref={searchButtonRef}
              type="button"
              onClick={() =>
                searchShown ? closeSearch() : setSearchRequested(true)
              }
              class={`${ghostIconClass} aria-expanded:bg-tint-strong aria-expanded:text-ink-50`}
              aria-label="Search"
              aria-expanded={searchShown}
              title="Search"
            >
              <Search class="h-4 w-4 text-ink-100" aria-hidden="true" />
            </button>
            <button
              type="button"
              onClick={onToggleSidebar}
              class={`${ghostIconClass} max-md:hidden`}
              aria-label="Collapse sidebar"
              aria-expanded={true}
              title="Collapse sidebar"
            >
              <PanelLeft class="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              type="button"
              onClick={onClose}
              class={`md:hidden ${ghostIconClass}`}
              aria-label="Close sidebar"
              title="Close"
            >
              <X class="w-4 h-4" />
            </button>
          </div>

          <div class="mt-3 space-y-1">
            {searchShown && (
              <SearchBar
                search={search}
                resultCount={results.length}
                onDismiss={closeSearch}
              />
            )}
            <button
              type="button"
              onClick={onNewChat}
              disabled={loading}
              class="sidebar-nav-item pressable"
            >
              <Compose class="sidebar-nav-icon" aria-hidden="true" />
              New chat
            </button>
          </div>
        </header>

        <div
          class={`flex min-h-0 flex-1 flex-col overflow-y-auto touch-scroll scrollbar-thin px-3 pb-3 pt-0.5 ${expandedOnly}`}
        >
          {!searching && (
            <div class="flex-none">
              <SidebarNav destinations={destinations} />
            </div>
          )}

          {searching && (
            <div class="flex items-baseline justify-between gap-2 px-2 pb-1.5 pt-3">
              <span class="text-[11.5px] font-medium text-ink-400">
                Results
              </span>
              <span class="flex items-baseline gap-2">
                <span class="text-[11px] tabular-nums text-ink-400">
                  {results.length} of {model.totalChats}
                </span>
                <button
                  type="button"
                  onClick={search.clearAll}
                  class="rounded px-1 text-[11px] text-ink-400 transition-colors hover:text-ink-100"
                >
                  Clear
                </button>
              </span>
            </div>
          )}

          {!searching && (
            <div class="mt-4 flex flex-none items-end gap-1">
              <h2 class="min-w-0 flex-1">
                <button
                  type="button"
                  aria-expanded={projectsExpanded}
                  aria-controls={loading ? undefined : projectsListId}
                  onClick={() => setProjectsExpanded((expanded) => !expanded)}
                  class="group/label sidebar-section-label !pb-1.5 !pt-0 flex min-h-8 w-full items-end gap-1.5 text-start hover:text-ink-100"
                >
                  <span>Projects</span>
                  {!loading && (
                    <span class="sr-only">{`${model.totalProjects} projects`}</span>
                  )}
                  <ChevronRight
                    class={`h-3 w-3 flex-none self-end ${projectsExpanded ? "rotate-90 md:opacity-0 md:group-hover/label:opacity-100 md:group-focus-visible/label:opacity-100" : "rtl:rotate-180"}`}
                    aria-hidden="true"
                  />
                </button>
              </h2>
              {canCreateProject && (
                <button
                  type="button"
                  onClick={onNewProject}
                  aria-label="New project"
                  title="New project"
                  class="pressable grid h-8 w-6 flex-none place-items-center rounded-lg text-ink-300 hover:bg-tint-strong hover:text-ink-50 max-md:h-11 max-md:w-11"
                >
                  <Plus class="h-4 w-4 text-ink-200" aria-hidden="true" />
                </button>
              )}
            </div>
          )}

          {loading && <SidebarSkeleton />}

          {!searching &&
            !loading &&
            model.totalProjects === 0 &&
            model.totalChats === 0 && (
              <SidebarEmptyState onNewProject={onNewProject} />
            )}

          {searching && search.loading && (
            <p role="status" class="px-2 py-2 text-xs text-ink-400">
              Searching chats…
            </p>
          )}
          {searching && search.error && (
            <p role="alert" class="px-2 py-2 text-xs text-accent-red">
              {search.error}
            </p>
          )}
          {searching &&
            !search.loading &&
            !search.error &&
            results.length === 0 &&
            !messageSearch.loading &&
            messageSearch.hits.length === 0 && <SidebarNoMatches />}

          {searching &&
            results.map((hit) => (
              <SearchResultRow
                key={hit.doc.chat.id}
                hit={hit}
                active={hit.doc.chat.id === activeChatId}
                reason={search.describeMatch(hit)}
                onSelect={() => onSelectChat(hit.doc.chat.id)}
              />
            ))}

          {searching && (
            <SidebarMessageResults
              messages={messageSearch}
              chatTitle={chatTitle}
              onOpen={onOpenMessage}
            />
          )}

          {!searching && !loading && (
            <div
              id={projectsListId}
              class="flex-none space-y-2"
              hidden={!projectsExpanded}
            >
              {model.visibleProjects.map((node) => (
                <ProjectGroup
                  key={node.project.id}
                  project={node.project}
                  chats={node.chats}
                  activeChatId={activeChatId}
                  collapsed={collapsed[node.project.id] === true}
                  onToggle={() => onToggleProject(node.project.id)}
                  onNewChat={() => onNewChatInProject(node.project.id)}
                  onOpenContainer={() =>
                    onOpenProjectContainers(node.project.id)
                  }
                  onSelectChat={onSelectChat}
                  onDeleteChat={onDeleteChat}
                  onToggleChatUnread={onToggleChatUnread}
                  onForkChat={onForkChat}
                  onRenameChat={onRenameChat}
                  draggable={canReorderProjects}
                  dragging={drag.isDragging(node.project.id)}
                  dropPosition={drag.dropPositionOf(node.project.id)}
                  {...drag.handlersFor(node.project.id)}
                />
              ))}
            </div>
          )}

          {!searching && !loading && (
            <RecentChats
              chats={model.visibleLooseChats}
              activeChatId={activeChatId}
              onSelectChat={onSelectChat}
              onDeleteChat={onDeleteChat}
              onToggleChatUnread={onToggleChatUnread}
              onForkChat={onForkChat}
              onRenameChat={onRenameChat}
            />
          )}
        </div>

        {/* One card at most: a server release outranks application updates,
            which the Applications row already counts. */}
        {account?.authenticated && (
          <div class={expandedOnly}>
            {updateTag && dismissedNotice !== releaseNotice ? (
              <UpdateNotice
                tag={updateTag}
                onOpen={onOpenUpdates}
                onDismiss={() => onDismissNotice(releaseNotice)}
              />
            ) : (
              !!appUpdates &&
              onOpenApplications &&
              dismissedNotice !== appsNotice && (
                <UpdateNotice
                  tag={String(appUpdates)}
                  applications
                  onOpen={onOpenApplications}
                  onDismiss={() => onDismissNotice(appsNotice)}
                />
              )
            )}
            <div class="safe-bottom-control flex-none px-3 pt-1">
              <AccountMenu email={account.email} items={accountItems} />
            </div>
          </div>
        )}
      </aside>
    </>
  );
}
