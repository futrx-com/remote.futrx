import type { SyntheticEvent } from "react";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import type { ChatSearchHit } from "@/core/models/conversationSearch.ts";
import type { MessageSearch } from "@/modules/chat/hooks/useMessageSearch.ts";
import { SidebarSearchResults } from "@/modules/workspace/ui/web/sidebar/SidebarSearchResults.web.tsx";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { WorkspaceSidebarModel } from "@/modules/workspace/models/workspace.ts";
import { useId, useState } from "react";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch.ts";
import { useProjectDragReorder } from "@/modules/workspace/hooks/useProjectDragReorder.web.ts";
import { ProjectGroup } from "@/modules/workspace/ui/web/sidebar/ProjectGroup.web.tsx";
import { SidebarEmptyState } from "@/modules/workspace/ui/web/sidebar/SidebarEmptyState.web.tsx";
import { SidebarSkeleton } from "@/modules/workspace/ui/web/sidebar/SidebarSkeleton.web.tsx";
import { SearchBar } from "@/modules/workspace/ui/web/search/SearchBar.web.tsx";
import { UpdateNotice } from "@/modules/workspace/ui/web/sidebar/UpdateNotice.web.tsx";
import { AccountMenu } from "@/modules/workspace/ui/web/sidebar/AccountMenu.web.tsx";
import type { RowMenuItem } from "@/modules/workspace/ui/web/sidebar/RowMenu.web.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.web.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import {
  ChevronRight,
  Compose,
  PanelLeft,
  Plus,
  X,
} from "@/core/ui/web/icons.web.tsx";
import {
  SidebarNav,
  type SidebarDestination,
} from "@/modules/workspace/ui/web/sidebar/SidebarNav.web.tsx";
import { WorkspaceNavigationRail } from "@/modules/workspace/ui/web/sidebar/WorkspaceNavigationRail.web.tsx";
import { RecentChats } from "@/modules/workspace/ui/web/sidebar/RecentChats.web.tsx";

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
  dismissedNotices,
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
  onDeleteChat: (chat: ChatMeta, event: SyntheticEvent) => void;
  onToggleChatUnread: (chat: ChatMeta, event: SyntheticEvent) => void;
  onForkChat: (chat: ChatMeta, event: SyntheticEvent) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
  onReorderProjects: (projectIds: string[]) => void;
  onOpenProjectContainers: (projectId: string, tab?: "general") => void;
  updateTag: string | null;
  appUpdates?: number;
  /** Which application versions are waiting; a new one reopens the card. */
  appUpdatesKey: string;
  dismissedNotices: { core: string | null; apps: string | null };
  onDismissNotice: (kind: "core" | "apps", version: string) => void;
  onOpenApplications?: () => void;
  onOpenUpdates: () => void;
  accountItems: RowMenuItem[];
  /** Starts a chat in whichever project the user is working in. */
  onNewChat: () => void;
}) {
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  const searching = search.isSearching;
  const results = search.outcome.hits;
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
        data-open={open}
        className={`drawer-backdrop md:hidden fixed inset-0 z-30 bg-black/50
                ${open ? "opacity-100 pointer-events-auto" : "opacity-0 pointer-events-none"}`}
        onClick={onClose}
      />
      <aside
        data-open={open ? "true" : "false"}
        data-collapsed={sidebarCollapsed ? "true" : "false"}
        className="codex-sidebar drawer-panel mobile-sheet safe-top fixed md:relative z-40 inset-y-0 left-0 w-[min(88vw,340px)] md:w-[292px] flex-none bg-sidebar flex flex-col shadow-modal md:shadow-none"
      >
        <WorkspaceNavigationRail
          destinations={destinations}
          onExpand={onToggleSidebar}
          account={
            account?.authenticated && (
              <AccountMenu email={account.email} items={accountItems} compact />
            )
          }
        />
        <header className="sidebar-expanded flex-none px-3 pt-3">
          <div className="mobile-fixed-header flex min-h-9 items-center gap-1">
            <a
              href="/"
              aria-label="Remote chat home"
              className="flex min-w-0 flex-1 items-center gap-2.5 ps-2.5 rounded-md focus-visible:outline focus-visible:outline-2 focus-visible:outline-accent-blue"
            >
              <img
                src="/brand-mark.png"
                alt=""
                aria-hidden="true"
                className="h-6 w-6 flex-none"
              />
              <span className="truncate text-[17px] tracking-tight font-semibold text-ink-50">
                Remote
              </span>
            </a>
            <ExtensionSlot name={EXTENSION_SLOTS.sidebarHeaderActions} />
            <button
              type="button"
              onClick={onToggleSidebar}
              className={`${ghostIconClass} max-md:hidden`}
              aria-label="Collapse sidebar"
              aria-expanded={true}
              title="Collapse sidebar"
            >
              <PanelLeft className="h-4 w-4" aria-hidden="true" />
            </button>
            <button
              type="button"
              onClick={onClose}
              className={`md:hidden ${ghostIconClass}`}
              aria-label="Close sidebar"
              title="Close"
            >
              <X className="w-4 h-4" />
            </button>
          </div>

          <div className="mt-4 space-y-0.5">
            <button
              type="button"
              onClick={onNewChat}
              disabled={loading}
              className="sidebar-nav-item sidebar-create pressable"
            >
              <Compose className="sidebar-nav-icon" aria-hidden="true" />
              New chat
            </button>
            <div className="py-1.5">
              <SearchBar
                search={search}
                resultCount={results.length}
                onDismiss={search.clearAll}
              />
            </div>
          </div>
        </header>

        <div className="sidebar-expanded flex min-h-0 flex-1 flex-col overflow-y-auto touch-scroll scrollbar-thin px-3 pb-3 pt-0.5">
          {!searching && (
            <div className="flex-none">
              <SidebarNav destinations={destinations} />
            </div>
          )}

          {searching && (
            <div className="flex items-baseline justify-between gap-2 px-2 pb-1.5 pt-3">
              <span className="text-[11.5px] font-medium text-ink-400">
                Results
              </span>
              <span className="flex items-baseline gap-2">
                <span className="text-[11px] tabular-nums text-ink-400">
                  {results.length} of {model.totalChats}
                </span>
                <button
                  type="button"
                  onClick={search.clearAll}
                  className="rounded px-1 text-[11px] text-ink-400 transition-colors hover:text-ink-100"
                >
                  Clear
                </button>
              </span>
            </div>
          )}

          {!searching && (
            <div className="mt-4 mb-1 flex flex-none items-center gap-1 border-t border-line pt-3">
              <h2 className="min-w-0 flex-1">
                <button
                  type="button"
                  aria-expanded={projectsExpanded}
                  aria-controls={loading ? undefined : projectsListId}
                  onClick={() => setProjectsExpanded((expanded) => !expanded)}
                  className="group/label sidebar-section-label !py-0 flex min-h-8 max-md:min-h-11 w-full items-center gap-1.5 text-start hover:text-ink-100"
                >
                  <span>Projects</span>
                  {!loading && (
                    <span className="sr-only">{`${model.totalProjects} projects`}</span>
                  )}
                  <ChevronRight
                    className={`h-3 w-3 flex-none ${projectsExpanded ? "rotate-90" : "rtl:rotate-180"}`}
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
                  className="pressable grid h-8 w-8 flex-none place-items-center rounded-lg text-ink-300 hover:bg-tint-strong hover:text-ink-50 max-md:h-11 max-md:w-11"
                >
                  <Plus className="h-4 w-4 text-ink-200" aria-hidden="true" />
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

          {searching && (
            <SidebarSearchResults
              search={search}
              activeChatId={activeChatId}
              onSelectChat={onSelectChat}
              messageSearch={messageSearch}
              chatTitle={chatTitle}
              onOpenMessage={onOpenMessage}
            />
          )}

          {!searching && !loading && (
            <div
              id={projectsListId}
              className="flex-none space-y-2"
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
                  onOpenContainer={(tab) =>
                    onOpenProjectContainers(node.project.id, tab)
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
          <div className="sidebar-expanded">
            {updateTag && dismissedNotices.core !== updateTag ? (
              <UpdateNotice
                tag={updateTag}
                onOpen={onOpenUpdates}
                onDismiss={() => onDismissNotice("core", updateTag)}
              />
            ) : (
              !!appUpdates &&
              onOpenApplications &&
              dismissedNotices.apps !== appUpdatesKey && (
                <UpdateNotice
                  tag={String(appUpdates)}
                  applications
                  onOpen={onOpenApplications}
                  onDismiss={() => onDismissNotice("apps", appUpdatesKey)}
                />
              )
            )}
            <div className="safe-bottom-control flex-none border-t border-line px-3 pt-2">
              <AccountMenu email={account.email} items={accountItems} />
            </div>
          </div>
        )}
      </aside>
    </>
  );
}
