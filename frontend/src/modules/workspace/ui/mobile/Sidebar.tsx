import { useState } from "react";
import { Image, Modal, Pressable, ScrollView, View } from "react-native";
import { Div, Button, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useTheme } from "@/core/ui/mobile/Controls";
import {
  ChatRow,
  type ChatActions,
} from "@/modules/workspace/ui/mobile/ChatRow";
import { ProjectGroup } from "@/modules/workspace/ui/mobile/ProjectGroup";
import { RowMenu } from "@/modules/workspace/ui/mobile/RowMenu";
import { SearchBar } from "./SearchBar";
import { SearchResults } from "./SearchResults";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import { useSidebarState } from "@/modules/workspace/hooks/useSidebarState";
import { useWorkspaceSidebar } from "@/modules/workspace/hooks/useWorkspaceSidebar";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions";
import type { ChatMeta } from "@/modules/chat/models/chat";
import { themeVars } from "@/styles/themeVars";
import { palette } from "@/styles/theme";

const RECENT_PAGE = 30;

export function Sidebar({
  desktop = false,
  state: s,
  search,
  createProject,
  openProject,
  close,
  panel,
}: {
  desktop?: boolean;
  state: WorkspaceState;
  search: WorkspaceSearch;
  createProject: () => void;
  openProject: (id: string) => void;
  close: () => void;
  panel: (name: string) => void;
}) {
  const dark = useTheme().canvas === palette.dark.canvas;
  const sidebar = useSidebarState(!desktop, close, s.projects, s.chats);
  const { workspaceSidebarService } = useWorkspaceSidebar();
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  const [showProjects, setShowProjects] = useState(true);
  const [recentLimit, setRecentLimit] = useState(RECENT_PAGE);
  const [deleting, setDeleting] = useState<ChatMeta>();
  const email = s.session?.email || "";
  const model = workspaceSidebarService.model(s.chats, s.projects);
  const searching = search.isSearching;

  function choose(id: string, project?: string) {
    s.open(id, project);
    panel("");
  }
  const actions: ChatActions = {
    onSelectChat: (id) => choose(id),
    onDeleteChat: setDeleting,
    onToggleChatUnread: (chat) => s.run(() => s.toggleChatUnread(chat)),
    onForkChat: (chat) => s.run(() => s.forkChat(chat.id)),
    onRenameChat: (chat, title) => {
      const next = title.trim();
      if (next && next !== chat.title)
        s.run(() => s.patch({ title: next }, chat.id));
    },
  };
  const row = (chat: ChatMeta) => (
    <ChatRow
      key={chat.id}
      chat={chat}
      active={chat.id === s.active}
      actions={actions}
    />
  );
  const recent = [...model.visibleLooseChats].sort(
    (a, b) => b.lastMessageAt - a.lastMessageAt,
  );

  return (
    <Div
      className={desktop ? "flex" : "absolute inset-0 z-30 flex bg-black/50"}
    >
      <Div
        className={`h-full bg-sidebar ${desktop ? "w-[292px]" : "w-[340px] max-w-[88%]"}`}
      >
        <Div className="px-3 pt-3">
          <Div className="flex min-h-9 items-center gap-1">
            <Div className="flex min-w-0 flex-1 items-center gap-2.5 pl-2.5">
              <Image
                source={require("../../../../../public/brand-mark.png")}
                style={{ width: 24, height: 24 }}
              />
              <Span className="truncate text-[17px] tracking-tight font-semibold text-ink-50">
                Remote
              </Span>
            </Div>
            <Button
              onClick={close}
              label={desktop ? "Collapse sidebar" : "Close sidebar"}
              className="grid h-8 w-8 max-md:h-11 max-md:w-11 place-items-center rounded-lg text-ink-300 hover:bg-tint-strong"
            >
              <Ico name={desktop ? "PanelRight" : "X"} className="h-4 w-4" />
            </Button>
          </Div>

          <Div className="mt-4 space-y-0.5">
            <Button
              onClick={() => choose("", s.projectId)}
              disabled={!s.loaded}
              className="sidebar-nav-item font-semibold text-ink-50"
            >
              <Ico name="Compose" className="h-[18px] w-[18px]" />
              <Span>New chat</Span>
            </Button>
            <Div className="py-1.5">
              <SearchBar search={search} />
            </Div>
          </Div>
        </Div>

        <ScrollView
          className="flex-1 px-3"
          keyboardShouldPersistTaps="handled"
          contentContainerStyle={{ paddingBottom: 12 }}
        >
          {!searching && (
            <Button
              onClick={() => panel("applications")}
              className="sidebar-nav-item font-medium text-ink-200"
            >
              <Ico
                name="InstallPackage"
                className="h-[18px] w-[18px] text-ink-300"
              />
              <Span className="flex-1">Applications</Span>
            </Button>
          )}

          {searching ? (
            <SearchResults
              search={search}
              active={s.active}
              total={model.totalChats}
              onSelect={choose}
              chatTitle={(id) =>
                s.chats.find((chat) => chat.id === id)?.title || "Untitled"
              }
            />
          ) : (
            <Div className="mt-4 mb-1 flex items-center gap-1 border-t border-line pt-3">
              <Button
                onClick={() => setShowProjects(!showProjects)}
                aria-expanded={showProjects}
                className="flex min-h-8 max-md:min-h-11 flex-1 items-center gap-1.5 px-2"
              >
                <Span className="text-xs font-semibold text-ink-300">
                  Projects
                </Span>
                <Ico
                  name={showProjects ? "ChevronDown" : "ChevronRight"}
                  className="h-3 w-3 text-ink-300"
                />
              </Button>
              {canCreateProject && (
                <Button
                  onClick={createProject}
                  label="New project"
                  className="grid h-8 w-8 max-md:h-11 max-md:w-11 place-items-center rounded-lg hover:bg-tint-strong"
                >
                  <Ico name="Plus" className="h-4 w-4 text-ink-200" />
                </Button>
              )}
            </Div>
          )}

          {!s.loaded && (
            <Div role="progressbar" className="gap-2 pt-2">
              {["w-[42%]", "w-[70%]", "w-[54%]", "w-[63%]", "w-[46%]"].map(
                (width) => (
                  <Div
                    key={width}
                    className={`h-3 rounded bg-tint-strong animate-pulse ${width}`}
                  />
                ),
              )}
            </Div>
          )}

          {s.loaded &&
            !searching &&
            !model.totalProjects &&
            !model.totalChats && (
              <Div className="mx-1 items-center rounded-card border border-dashed border-line-strong px-4 py-8">
                <Ico name="Folder" className="mb-3 h-7 w-7 text-ink-400" />
                <Span className="text-[13px] font-medium text-ink-100">
                  No projects yet
                </Span>
                <Span className="mt-1.5 text-center text-xs text-ink-400">
                  Keep chats and files together for each goal, client, or idea.
                </Span>
              </Div>
            )}

          {!searching && showProjects && (
            <Div className="space-y-2">
              {model.visibleProjects.map((node) => (
                <ProjectGroup
                  key={node.project.id}
                  project={node.project}
                  chats={node.chats}
                  activeChatId={s.active || null}
                  collapsed={sidebar.collapsed[node.project.id] === true}
                  onToggle={() => sidebar.toggleCollapsed(node.project.id)}
                  onNewChat={() => choose("", node.project.id)}
                  onOpenContainer={() => openProject(node.project.id)}
                  actions={actions}
                />
              ))}
            </Div>
          )}

          {!searching && !!recent.length && (
            <Div>
              <Span className="sidebar-section-label text-xs font-semibold text-ink-300">
                Other chats
              </Span>
              {recent
                .filter((c, i) => i < recentLimit || c.id === s.active)
                .map(row)}
              {recent.length > recentLimit && (
                <Button
                  onClick={() => setRecentLimit(recentLimit + RECENT_PAGE)}
                  className="flex min-h-8 items-center px-2.5 text-sm text-ink-300"
                >
                  Show more
                </Button>
              )}
            </Div>
          )}
        </ScrollView>

        {!!s.update && sidebar.dismissedNotices.core !== s.update && (
          <Div className="mx-3 mb-2 rounded-panel border border-line bg-raised p-3.5">
            <Div className="flex items-center gap-3">
              <Div className="grid h-9 w-9 place-items-center rounded-full bg-tint-strong">
                <Ico name="Download" className="h-4 w-4 text-ink-50" />
              </Div>
              <Div className="min-w-0 flex-1">
                <Span className="text-sm font-semibold text-ink-50">
                  Update available
                </Span>
                <Span className="text-xs text-ink-300">
                  {`Release ${s.update} is ready to install`}
                </Span>
              </Div>
              <Button
                onClick={() => sidebar.dismissNotice("core", s.update)}
                label="Dismiss"
                className="grid h-7 w-7 place-items-center rounded-lg text-ink-400"
              >
                <Ico name="X" className="h-3.5 w-3.5" />
              </Button>
            </Div>
            <Button
              onClick={() => panel("updates")}
              className="mt-3 flex h-9 max-md:h-11 items-center justify-center rounded-full bg-accent-blue text-[13px] font-semibold text-on-accent"
            >
              Update now
            </Button>
          </Div>
        )}

        <Div className="border-t border-line px-3 py-2">
          <RowMenu
            label={`Account menu for ${email}`}
            openAbove
            className="sidebar-nav-item"
            trigger={
              <>
                <Div className="grid h-7 w-7 place-items-center rounded-full bg-tint-strong">
                  <Span className="text-xs font-semibold text-ink-200">
                    {(email[0] || "?").toUpperCase()}
                  </Span>
                </Div>
                <Span className="min-w-0 flex-1 truncate text-sm text-ink-300">
                  {email}
                </Span>
                <Ico name="ChevronDown" className="h-3.5 w-3.5 text-ink-200" />
              </>
            }
            items={[
              ...(
                [
                  ["Settings", "Settings", "settings"],
                  ["Appearance", "Monitor", "appearance"],
                  ["Notifications", "Bell", "notifications"],
                  ...(s.session?.isAdmin
                    ? ([["Usage", "Activity", "usage"]] as const)
                    : []),
                  ["Security", "ShieldCheck", "security"],
                  ["Updates", "Download", "updates"],
                ] as const
              ).map(([label, icon, id]) => ({
                label,
                icon,
                badge: id === "updates" ? s.update || undefined : undefined,
                onSelect: () => panel(id),
              })),
              {
                label: "Log out",
                icon: "LogOut" as const,
                separated: true,
                onSelect: () => s.run(s.logout),
              },
            ]}
          />
        </Div>
      </Div>
      {!desktop && (
        <Pressable
          className="flex-1"
          accessibilityLabel="Dismiss sidebar"
          onPress={close}
        />
      )}

      <Modal
        transparent
        visible={!!deleting}
        onRequestClose={() => setDeleting(undefined)}
        animationType="fade"
      >
        <View
          style={[{ flex: 1 }, themeVars[dark ? "dark" : "light"]]}
          className="items-center justify-center bg-black/60 px-4"
        >
          <Div className="w-full max-w-[400px] rounded-panel border border-line bg-raised p-5 shadow-modal">
            <Span className="text-base font-semibold text-ink-50">
              Delete chat
            </Span>
            <Span className="mt-2 text-sm text-ink-300">
              {`"${deleting?.title || "Untitled chat"}" and its full message history will be permanently removed. This action cannot be undone.`}
            </Span>
            <Div className="mt-4 flex justify-end gap-2">
              <Button
                onClick={() => setDeleting(undefined)}
                className="flex h-10 items-center rounded-full px-4 text-[13px] font-semibold text-ink-200"
              >
                Cancel
              </Button>
              <Button
                onClick={() => {
                  const id = deleting!.id;
                  setDeleting(undefined);
                  s.run(() => s.deleteChat(id));
                }}
                className="flex h-10 items-center rounded-full bg-accent-red px-4 text-[13px] font-semibold text-on-accent"
              >
                Delete chat
              </Button>
            </Div>
          </Div>
        </View>
      </Modal>
    </Div>
  );
}
