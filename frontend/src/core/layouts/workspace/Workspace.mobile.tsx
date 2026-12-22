import { ChatSkeleton } from "@/modules/chat/ui/mobile/ChatSkeleton";
import { useNativePushLifecycle } from "@/modules/notifications/hooks/useNativePushLifecycle";
import { useNativeSurfaces } from "@/modules/applications/hooks/useNativeSurfaces";
import type { WorkspaceSlots } from "@/core/layouts/workspace/slots.mobile";
import type { ProjectSettingsTab } from "@/core/models/routes";
import { useChatJumpNavigation } from "@/modules/workspace/hooks/useChatJumpNavigation";
import { FindResults } from "@/modules/chat/ui/mobile/FindResults";
import { AppDrawer } from "@/core/layouts/appDrawer/AppDrawer";
import { useEffect, useState } from "react";
import {
  BackHandler,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StatusBar,
  Text,
  View,
  useColorScheme,
  useWindowDimensions,
} from "react-native";
import { MobileThemeProvider } from "@/core/hooks/useMobileTheme.mobile";
import { themeVars } from "@/styles/themeVars";
import { SafeAreaView } from "react-native-safe-area-context";
import { useNativeSidebarSearch } from "@/modules/workspace/hooks/useNativeSidebarSearch";
import { useWorkspace } from "@/modules/workspace/hooks/useMobileWorkspace";
import { Tool, Icon, useTheme } from "@/core/ui/mobile/Controls";
import { palette } from "@/styles/theme";
import { Sidebar } from "@/core/layouts/workspace/Sidebar.mobile";
import { Transcript } from "@/modules/chat/ui/mobile/Transcript";
import { ChatComposer } from "@/core/layouts/chat/ChatComposer";

import { AppIcon } from "@/modules/applications/ui/mobile/AppIcon";

export function Workspace({
  url,
  onDisconnect,
  slots,
}: {
  url: string;
  onDisconnect: (loggedOut?: boolean) => void;
  slots: WorkspaceSlots;
}) {
  const state = useWorkspace(url, onDisconnect);
  const system = useColorScheme();
  const theme =
    state.mode === "light" || (state.mode === "system" && system === "light")
      ? palette.light
      : palette.dark;
  return (
    <MobileThemeProvider value={theme}>
      <slots.Providers
        session={state.session}
        userSettings={state.userSettings}
      >
        <View
          style={[
            { flex: 1 },
            themeVars[theme === palette.dark ? "dark" : "light"],
          ]}
        >
          <Shell state={state} url={url} slots={slots} />
        </View>
      </slots.Providers>
    </MobileThemeProvider>
  );
}
function Shell({
  state: s,
  url,
  slots,
}: {
  state: ReturnType<typeof useWorkspace>;
  url: string;
  slots: WorkspaceSlots;
}) {
  const t = useTheme();
  const sidebarSearch = useNativeSidebarSearch(s);
  const desktop = useWindowDimensions().width >= 768;
  const [collapsed, collapse] = useState(false);
  const pinned = desktop && !collapsed;
  const project = s.projects.find((p) => p.id === s.projectId);
  const [sidebar, show] = useState(false);
  const pathname = new URL(url).pathname;
  const [projectForm, showProjectForm] = useState(false);
  const [infoProjectId, setInfoProjectId] = useState(
    pathname.match(/^\/projects\/([^/]+)\/settings(?:\/|$)/)?.[1],
  );
  const [infoTab, setInfoTab] = useState<ProjectSettingsTab>(
    (pathname.match(/^\/projects\/[^/]+\/settings\/([^/]+)/)?.[1] as
      ProjectSettingsTab | undefined) ?? "info",
  );
  const infoProject = s.projects.find((item) => item.id === infoProjectId);
  function openProject(id: string) {
    change("");
    setInfoTab("info");
    setInfoProjectId(id);
  }
  const createProject = () => showProjectForm(true);
  const [panel, setPanel] = useState(
    pathname.startsWith("/settings/")
      ? pathname.slice("/settings/".length)
      : "",
  );
  const [drawer, launch] = useState("");
  useEffect(() => launch(""), [s.projectId]);
  const [search, toggle] = useState(false);
  const [query, find] = useState("");
  const [focusFind, setFocusFind] = useState(false);
  const [findResultsOpen, showFindResults] = useState(false);
  const openMatch = useChatJumpNavigation(query, () => showFindResults(false));
  const activeChatId = s.active;
  function showMatch(query: string) {
    if (!search) setFocusFind(false);
    toggle(true);
    find(query);
    showFindResults(false);
  }
  function change(name: string) {
    show(false);
    launch("");
    setPanel(name);
    setInfoProjectId(undefined);
  }
  useEffect(() => {
    const listener = BackHandler.addEventListener("hardwareBackPress", () => {
      if (sidebar) show(false);
      else if (drawer) launch("");
      else if (panel) setPanel("");
      else if (infoProjectId) setInfoProjectId(undefined);
      else if (search) toggle(false);
      else return false;
      return true;
    });
    return () => listener.remove();
  }, [sidebar, panel, search, drawer, infoProjectId]);
  useNativePushLifecycle({
    origin: s.origin,
    account: s.session?.email,
    chatId: panel || infoProjectId || drawer || sidebar ? undefined : s.active,
    openChat: (id) => {
      change("");
      s.open(id);
    },
  });
  const extensions = s.extensions.filter(
    (app) => app.global || app.projectIds?.includes(s.projectId || ""),
  );
  const surfaces = useNativeSurfaces(extensions, s.projectId);
  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: t.canvas }}>
      <StatusBar
        barStyle={t === palette.dark ? "light-content" : "dark-content"}
      />
      <KeyboardAvoidingView
        style={{ flex: 1 }}
        behavior={Platform.OS === "ios" ? "padding" : undefined}
      >
        <View style={{ flex: 1, flexDirection: "row" }}>
          {pinned && !panel && (
            <Sidebar
              desktop
              search={sidebarSearch}
              createProject={createProject}
              openProject={openProject}
              state={s}
              close={() => collapse(true)}
              panel={change}
            />
          )}
          <View style={{ flex: 1, minWidth: 0 }}>
            {infoProject ? (
              <slots.ProjectSettings
                key={infoProject.id}
                source={{
                  projects: s.projects,
                  projectId: infoProject.id,
                  activeTab: infoTab,
                  showTab: (_id, tab) => setInfoTab(tab),
                  deleteProject: s.deleteProject,
                  showChat: () => setInfoProjectId(undefined),
                  openChat: (id) => {
                    change("");
                    s.open(id);
                  },
                }}
                onBack={() => setInfoProjectId(undefined)}
                onApplicationsSettled={s.refreshExtensions}
              />
            ) : panel ? (
              <slots.GlobalSettings id={panel} state={s} change={change} />
            ) : !s.error &&
              (!s.loaded ||
                s.active === undefined ||
                (s.active && !s.ready && !s.blocks.length)) ? (
              <ChatSkeleton onMenu={pinned ? undefined : () => show(true)} />
            ) : (
              <>
                <View
                  style={{
                    flexDirection: desktop ? "row" : "column",
                    alignItems: desktop ? "center" : "stretch",
                    borderBottomWidth: desktop ? 0 : 1,
                    borderColor: t.line,
                  }}
                >
                  <View
                    style={
                      desktop
                        ? { flex: 1, minWidth: 0, paddingHorizontal: 20 }
                        : undefined
                    }
                    className="flex-row items-center px-3.5 min-h-[56px] gap-2"
                  >
                    {!pinned && (
                      <Tool
                        name="Menu"
                        label="Open chats"
                        onPress={() => (desktop ? collapse(false) : show(true))}
                      />
                    )}
                    <Pressable
                      disabled={desktop}
                      onPress={() => show(true)}
                      className="flex-1 flex-row gap-2 items-center min-h-11"
                    >
                      <Icon
                        name={s.projectId ? "Folder" : "Compose"}
                        size={18}
                      />
                      {desktop && project && (
                        <Text
                          numberOfLines={1}
                          className="font-sans text-sm"
                          style={{ maxWidth: "40%", color: t.muted }}
                        >
                          {project.name} /
                        </Text>
                      )}
                      <Text
                        numberOfLines={1}
                        className="font-medium flex-1 text-sm"
                        style={{ color: t.bright }}
                      >
                        {s.chat?.title || "New chat"}
                      </Text>
                    </Pressable>
                    <Tool
                      name="Search"
                      disabled={!activeChatId}
                      label="Find in chat"
                      onPress={() => {
                        setFocusFind(!search);
                        toggle(!search);
                        if (!search) showFindResults(true);
                      }}
                    />
                  </View>
                  <View
                    style={desktop ? { maxWidth: "45%" } : undefined}
                    className="flex-row justify-end items-center px-1.5 h-12"
                  >
                    <ScrollView
                      horizontal
                      showsHorizontalScrollIndicator={false}
                      contentContainerStyle={{
                        flexGrow: 1,
                        justifyContent: "flex-end",
                        alignItems: "center",
                      }}
                    >
                      {extensions.map(({ application: app }) => (
                        <Pressable
                          key={app.id}
                          accessibilityRole="button"
                          accessibilityLabel={app.name}
                          accessibilityState={{ selected: drawer === app.id }}
                          className="w-9 h-10 items-center justify-center active:opacity-60"
                          hitSlop={3}
                          onPress={() =>
                            launch(drawer === app.id ? "" : app.id)
                          }
                        >
                          <AppIcon
                            application={app}
                            className="h-4 w-4 text-ink-300"
                          />
                        </Pressable>
                      ))}
                    </ScrollView>
                    <View
                      className="h-4 border-l mx-1"
                      style={{ borderColor: t.composerEdge }}
                    />
                    <Tool
                      size={18}
                      name="PanelRight"
                      label={
                        drawer === "launcher"
                          ? "Close surfaces"
                          : "Open surfaces"
                      }
                      disabled={!surfaces.length}
                      onPress={() =>
                        launch(drawer === "launcher" ? "" : "launcher")
                      }
                    />
                  </View>
                </View>
                {!s.connected && s.loaded && (
                  <Text
                    className="text-center font-sans text-xs p-1"
                    style={{ color: t.muted }}
                  >
                    Reconnecting…
                  </Text>
                )}
                <View style={{ flex: 1 }}>
                  <Transcript
                    key={"thread-" + s.active}
                    state={s}
                    onReveal={showMatch}
                  />
                  {search && activeChatId && (
                    <FindResults
                      key={activeChatId}
                      chatId={activeChatId}
                      query={query}
                      focus={focusFind}
                      listOpen={findResultsOpen}
                      onChange={(text) => {
                        find(text);
                        showFindResults(true);
                      }}
                      onShowResults={() => showFindResults(true)}
                      onClose={() => toggle(false)}
                      onSelect={(hit) =>
                        openMatch({ ...hit, chatId: activeChatId })
                      }
                    />
                  )}
                </View>
                <View
                  style={{
                    alignSelf: "center",
                    width: "100%",
                    maxWidth: 888,
                    marginBottom: desktop ? 14 : 0,
                  }}
                >
                  <ChatComposer key={"composer-" + s.active} state={s} />
                </View>
              </>
            )}
          </View>
          <AppDrawer
            state={s}
            apps={extensions}
            surfaces={surfaces}
            id={drawer}
            launch={launch}
          />
        </View>
        {!desktop && sidebar && (
          <Sidebar
            state={s}
            search={sidebarSearch}
            createProject={createProject}
            openProject={openProject}
            close={() => show(false)}
            panel={change}
          />
        )}
        <slots.CreateProject
          open={projectForm}
          projects={s.projects}
          onClose={() => showProjectForm(false)}
          onCreate={async (name) => {
            await s.addProject(name);
            change("");
          }}
        />
        {!!s.error && (
          <View
            className="absolute left-3 right-3 top-3 z-50 px-3 flex-row rounded-xl items-center"
            style={{ backgroundColor: t.raised }}
          >
            <Text
              accessibilityRole="alert"
              className="flex-1 font-sans text-sm py-3"
              style={{ color: t.error }}
            >
              {s.error}
            </Text>
            <Tool
              name="RotateCcw"
              label="Retry"
              onPress={() => {
                s.setError("");
                s.retry();
              }}
            />
            <Tool
              name="X"
              label="Dismiss error"
              onPress={() => s.setError("")}
            />
          </View>
        )}
      </KeyboardAvoidingView>
    </SafeAreaView>
  );
}
