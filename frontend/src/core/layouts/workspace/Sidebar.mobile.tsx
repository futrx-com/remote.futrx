import { useState } from "react";
import { Image, Modal, Pressable, ScrollView, View } from "react-native";
import { Div, Button, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useTheme } from "@/core/hooks/useMobileTheme.mobile";
import type { ChatActions } from "@/modules/workspace/ui/mobile/ChatRow";
import { ProjectGroup } from "@/core/layouts/workspace/ProjectGroup.mobile";
import { SearchBar } from "@/core/layouts/workspace/SearchBar.mobile";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot";
import { AccountMenu } from "@/modules/workspace/ui/mobile/sidebar/AccountMenu";
import { RecentChats } from "@/modules/workspace/ui/mobile/sidebar/RecentChats";
import { SidebarEmptyState } from "@/modules/workspace/ui/mobile/sidebar/SidebarEmptyState";
import { SidebarSkeleton } from "@/modules/workspace/ui/mobile/sidebar/SidebarSkeleton";
import { WorkspaceNavigationRail } from "@/modules/workspace/ui/mobile/sidebar/WorkspaceNavigationRail";
import { VariableReviewNotice } from "@/modules/projects/ui/mobile/VariableReviewNotice";
import { LimitResetNotice } from "@/modules/usage/ui/mobile/LimitResetNotice";
import { UpdateNotice } from "@/modules/workspace/ui/mobile/sidebar/UpdateNotice";
import { SidebarSearchResults } from "@/modules/workspace/ui/mobile/sidebar/SidebarSearchResults";
import type { WorkspaceSearch } from "@/modules/workspace/hooks/useWorkspaceSearch";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import { useSidebarState } from "@/modules/workspace/hooks/useSidebarState";
import { useWorkspaceSidebar } from "@/modules/workspace/hooks/useWorkspaceSidebar";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions";
import type { ChatMeta } from "@/modules/chat/models/chat";
import { themeVars } from "@/styles/themeVars";
import { palette } from "@/styles/theme";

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
  openProject: (id: string, tab?: "secrets") => void;
  close: () => void;
  panel: (name: string) => void;
}) {
  const dark = useTheme().canvas === palette.dark.canvas;
  const sidebar = useSidebarState(!desktop, close, s.projects, s.chats);
  const { workspaceSidebarService } = useWorkspaceSidebar();
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  const [showProjects, setShowProjects] = useState(true);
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
  const recent = model.visibleLooseChats;

  return (
    <Div
      className={desktop ? "flex" : "absolute inset-0 z-30 flex bg-black/50"}
    >
      <Div
        className={`h-full bg-sidebar ${desktop ? "w-[292px]" : "w-[340px] max-w-[88%]"}`}
      >
        <WorkspaceNavigationRail />
        <Div className="px-3 pt-3">
          <Div className="flex min-h-9 items-center gap-1">
            <Div className="flex min-w-0 flex-1 items-center gap-2.5 pl-2.5">
              <Image
                source={require("../../../../public/brand-mark.png")}
                style={{ width: 24, height: 24 }}
              />
              <Span className="truncate text-[17px] tracking-tight font-semibold text-ink-50">
                Remote
              </Span>
            </Div>
            <ExtensionSlot name={EXTENSION_SLOTS.sidebarHeaderActions} />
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
            <SidebarSearchResults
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

          {!s.loaded && <SidebarSkeleton />}

          {s.loaded &&
            !searching &&
            !model.totalProjects &&
            !model.totalChats && (
              <SidebarEmptyState onNewProject={createProject} />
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

          {!searching && (
            <RecentChats
              chats={recent}
              activeChatId={s.active || null}
              actions={actions}
            />
          )}
        </ScrollView>

        <VariableReviewNotice
          email={s.session?.authenticated ? email : ""}
          onOpen={(id) => {
            openProject(id, "secrets");
            if (!desktop) close();
          }}
        />
        <LimitResetNotice onOpen={() => panel("usage")} />
        {sidebar.dismissedNotices.core !== s.update && (
          <UpdateNotice
            coreTag={s.update || null}
            onOpen={() => panel("updates")}
            onDismiss={() => sidebar.dismissNotice("core", s.update)}
          />
        )}

        <Div className="border-t border-line px-3 py-2">
          <AccountMenu
            email={email}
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
