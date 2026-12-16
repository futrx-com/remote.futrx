import { AppDrawer } from "@/modules/applications/ui/mobile/AppDrawer";
import { useEffect, useState } from "react";
import {
  BackHandler,
  KeyboardAvoidingView,
  Platform,
  Pressable,
  ScrollView,
  StatusBar,
  Text,
  TextInput,
  View,
  useColorScheme,
  useWindowDimensions,
} from "react-native";
import { SafeAreaView } from "react-native-safe-area-context";
import { useWorkspace } from "@/modules/workspace/hooks/mobile/useMobileWorkspace";
import {
  Tool,
  Icon,
  type Glyph,
  ThemeContext,
  useTheme,
} from "@/core/ui/mobile/Controls";
import { palette } from "@/styles/theme";
import { Sidebar } from "@/modules/workspace/ui/mobile/Sidebar";
import { Transcript } from "@/modules/chat/ui/mobile/Transcript";
import { Composer } from "@/modules/chat/ui/mobile/Composer";
import { Panel } from "@/modules/settings/ui/mobile/Panels";

function glyph(id: string): Glyph {
  if (/code|editor|scratch-tab/.test(id)) return "Code";
  if (/file/.test(id)) return "Folder";
  if (/terminal/.test(id)) return "TerminalIcon";
  if (/browser/.test(id)) return "Globe";
  return "Boxes";
}

export function Workspace({
  url,
  onDisconnect,
}: {
  url: string;
  onDisconnect: () => void;
}) {
  const state = useWorkspace(url, onDisconnect);
  const system = useColorScheme();
  const theme =
    state.mode === "light" || (state.mode === "system" && system === "light")
      ? palette.light
      : palette.dark;
  return (
    <ThemeContext.Provider value={theme}>
      <Shell state={state} url={url} />
    </ThemeContext.Provider>
  );
}
function Shell({
  state: s,
  url,
}: {
  state: ReturnType<typeof useWorkspace>;
  url: string;
}) {
  const t = useTheme();
  const desktop = useWindowDimensions().width >= 768;
  const [collapsed, collapse] = useState(false);
  const pinned = desktop && !collapsed;
  const project = s.projects.find((p) => p.id === s.projectId);
  const [sidebar, show] = useState(false);
  const [panel, setPanel] = useState(
    new URL(url).pathname.split("/settings/")[1] || "",
  );
  const [drawer, launch] = useState("");
  useEffect(() => launch(""), [s.projectId]);
  const [search, toggle] = useState(false);
  const [query, find] = useState("");
  function change(name: string) {
    show(false);
    launch("");
    setPanel(name);
  }
  useEffect(() => {
    const listener = BackHandler.addEventListener("hardwareBackPress", () => {
      if (sidebar) show(false);
      else if (drawer) launch("");
      else if (panel) setPanel("");
      else if (search) toggle(false);
      else return false;
      return true;
    });
    return () => listener.remove();
  }, [sidebar, panel, search, drawer]);
  const extensions = s.extensions.filter(
    (app) => app.global || app.projectIds?.includes(s.projectId || ""),
  );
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
          {pinned && (
            <Sidebar
              desktop
              state={s}
              close={() => collapse(true)}
              panel={change}
            />
          )}
          <View style={{ flex: 1, minWidth: 0 }}>
            {panel ? (
              <Panel key={panel} id={panel} state={s} change={change} />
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
                    {search ? (
                      <TextInput
                        autoFocus
                        accessibilityLabel="Find in chat"
                        placeholder="Find in chat"
                        placeholderTextColor={t.muted}
                        className="flex-1 min-w-0 font-sans text-base"
                        style={{ color: t.text }}
                        value={query}
                        onChangeText={find}
                      />
                    ) : (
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
                    )}
                    <Tool
                      name={search ? "X" : "Search"}
                      size={18}
                      label={search ? "Close search" : "Find messages"}
                      onPress={() => {
                        toggle(!search);
                        find("");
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
                        <Tool
                          size={18}
                          name={glyph(app.id)}
                          key={app.id}
                          label={app.name}
                          onPress={() =>
                            launch(drawer === app.id ? "" : app.id)
                          }
                        />
                      ))}
                    </ScrollView>
                    <View
                      className="h-4 border-l mx-1"
                      style={{ borderColor: t.composerEdge }}
                    />
                    <Tool
                      size={18}
                      name="PanelRight"
                      label="Applications"
                      onPress={() => launch(drawer ? "" : "launcher")}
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
                <Transcript
                  key={"thread-" + s.active}
                  state={s}
                  query={search ? query : ""}
                />
                <View
                  style={{
                    alignSelf: "center",
                    width: "100%",
                    maxWidth: 888,
                    marginBottom: desktop ? 14 : 0,
                  }}
                >
                  <Composer key={"composer-" + s.active} state={s} />
                </View>
              </>
            )}
          </View>
          <AppDrawer state={s} apps={extensions} id={drawer} launch={launch} />
        </View>
        {!desktop && sidebar && (
          <Sidebar state={s} close={() => show(false)} panel={change} />
        )}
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
