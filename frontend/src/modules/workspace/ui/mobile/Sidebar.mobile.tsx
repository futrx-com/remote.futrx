import { useState } from "react";
import {
  Image,
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
} from "react-native";
import type { WorkspaceState } from "@/modules/workspace/hooks/mobile/useMobileWorkspace";
import { Row, Tool, Icon, Action, useTheme } from "@/core/ui/mobile/Controls";

export function Sidebar({
  desktop = false,
  state: s,
  close,
  panel,
}: {
  desktop?: boolean;
  state: WorkspaceState;
  close: () => void;
  panel: (name: string) => void;
}) {
  const t = useTheme();
  const [query, search] = useState("");
  const { expanded, toggle } = s;
  const [account, setAccount] = useState(false);
  const [onlyRunning, filter] = useState(false);
  const [showProjects, setShowProjects] = useState(true);
  const [form, setForm] = useState(false);
  const [name, setName] = useState("");
  const [details, setDetails] = useState("");
  const [editing, edit] = useState("");
  const [title, rename] = useState("");
  const term = query.trim().toLowerCase();
  const matches = (value: string) => value.toLowerCase().includes(term);
  const email = s.session?.email || "";
  function choose(id: string, project?: string) {
    s.open(id, project);
    if (desktop) panel("");
    else close();
  }
  function list(projectId?: string, all = false) {
    return s.chats
      .filter(
        (c) =>
          (c.projectId || undefined) === projectId &&
          (!onlyRunning || c.running) &&
          (all || matches(c.title || "New chat")),
      )
      .sort((a, b) => b.lastMessageAt - a.lastMessageAt);
  }
  function rows(chats: typeof s.chats) {
    return chats.map((chat) => (
      <View
        key={chat.id}
        className={
          desktop
            ? "flex-row items-center rounded-lg px-1.5"
            : "flex-row items-center rounded-lg min-h-11 px-1.5"
        }
        style={{ backgroundColor: s.active === chat.id ? t.tint : undefined }}
      >
        <Pressable
          accessibilityRole="button"
          className={
            desktop
              ? "flex-1 min-h-9 flex-row items-center gap-1 px-2"
              : "flex-1 min-h-11 flex-row items-center gap-1 px-2"
          }
          onPress={() => choose(chat.id)}
        >
          {chat.running && (
            <View
              className="w-2 h-2 rounded-full"
              style={{ backgroundColor: t.link }}
            />
          )}
          <Text
            numberOfLines={1}
            className={
              s.active === chat.id
                ? "font-semibold text-sm flex-1"
                : "font-sans text-sm flex-1"
            }
            style={{ color: s.active === chat.id ? t.bright : t.muted }}
          >
            {chat.title || "New chat"}
          </Text>
        </Pressable>
        <Tool
          name="MoreHorizontal"
          label={"Actions for " + chat.title}
          onPress={() => {
            edit(editing === chat.id ? "" : chat.id);
            rename(chat.title);
          }}
        />
        {editing === chat.id && (
          <View
            className="absolute inset-0 flex-row items-center px-2 rounded-lg"
            style={{ backgroundColor: t.raised }}
          >
            <TextInput
              accessibilityLabel="Chat title"
              className="flex-1 text-sm font-sans"
              style={{ color: t.text }}
              value={title}
              onChangeText={rename}
            />
            <Tool
              name="Check"
              label="Save title"
              onPress={() =>
                s.run(async () => {
                  await s.patch({ title: title.trim() }, chat.id);
                  edit("");
                })
              }
            />
            <Tool name="X" label="Cancel rename" onPress={() => edit("")} />
          </View>
        )}
      </View>
    ));
  }
  return (
    <View
      className={desktop ? "flex-row" : "absolute inset-0 z-30 flex-row"}
      style={{ backgroundColor: "rgba(0,0,0,0.52)" }}
    >
      <View
        className={
          desktop
            ? "h-full w-[292px] pt-2"
            : "h-full w-[340px] max-w-[88%] pt-3"
        }
        style={{ backgroundColor: t.sidebar }}
      >
        <View className="px-[22px] pr-4 flex-row items-center gap-2.5 min-h-[44px]">
          <Image
            source={require("../../../../../public/brand-mark.png")}
            style={{ width: 24, height: 24 }}
          />
          <Text
            className="font-semibold text-[17px] tracking-[-0.4px] flex-1"
            style={{ color: t.bright }}
          >
            Remote
          </Text>
          <Tool
            name={desktop ? "PanelRight" : "X"}
            label="Close sidebar"
            onPress={close}
          />
        </View>
        <View className="px-3 mt-4 gap-2.5">
          <Row label="New chat" name="Compose" onPress={() => choose("")} />
          <View
            className="flex-row items-center px-2.5 gap-2 h-12 border rounded-xl"
            style={{ backgroundColor: t.canvas, borderColor: t.composerEdge }}
          >
            <Icon name="Search" size={19} />
            <TextInput
              accessibilityLabel="Search projects and chats"
              placeholder="Search"
              placeholderTextColor={t.subtle}
              className="min-w-0 flex-1 text-base font-sans"
              style={{ color: t.text, minWidth: 0, width: 0 }}
              value={query}
              onChangeText={search}
            />
            <View
              className="h-4 border-l"
              style={{ borderColor: t.composerEdge }}
            />
            <Tool
              name={onlyRunning ? "Check" : "SlidersHorizontal"}
              label="Filter running chats"
              onPress={() => filter(!onlyRunning)}
            />
          </View>
          {onlyRunning && (
            <Text
              className="text-xs font-medium px-2"
              style={{ color: t.link }}
            >
              Running chats
            </Text>
          )}
        </View>
        <ScrollView className="flex-1 px-3" keyboardShouldPersistTaps="handled">
          <View className="flex-row items-center pl-2 pr-1 h-10 mb-0.5">
            <Pressable
              className="flex-1 flex-row gap-1.5 items-center"
              onPress={() => setShowProjects(!showProjects)}
            >
              <Text
                className="font-semibold text-xs"
                style={{ color: t.muted }}
              >
                Projects
              </Text>
              <Icon
                name={showProjects ? "ChevronDown" : "ChevronRight"}
                size={11}
              />
            </Pressable>
            <Tool
              name="Plus"
              label="New project"
              onPress={() => setForm(!form)}
            />
          </View>
          {form && (
            <View className="gap-2 py-2">
              <TextInput
                accessibilityLabel="Project name"
                placeholder="Project name"
                placeholderTextColor={t.muted}
                className="h-11 px-3 rounded-lg font-sans"
                style={{ backgroundColor: t.surface, color: t.text }}
                value={name}
                onChangeText={setName}
              />
              <Action
                label="Create project"
                disabled={!name.trim() || s.busy}
                onPress={() =>
                  s.run(async () => {
                    await s.addProject(name.trim());
                    if (desktop) panel("");
                    else close();
                  })
                }
              />
            </View>
          )}
          {showProjects &&
            s.projects.map((p) => {
              const chats = list(p.id, matches(p.name));
              if ((onlyRunning || !matches(p.name)) && !chats.length)
                return null;
              const open = !!term || (expanded[p.id] ?? s.projectId === p.id);
              const flip = () => toggle((prev) => ({ ...prev, [p.id]: !open }));
              return (
                <View key={p.id} className="mb-1">
                  <View className="flex-row items-center pl-2.5 min-h-12">
                    <Pressable
                      accessibilityRole="button"
                      accessibilityState={{ expanded: open }}
                      className="flex-1 flex-row items-center gap-3 min-h-12"
                      onPress={flip}
                    >
                      <Icon name="Folder" size={18} />
                      <Text
                        numberOfLines={1}
                        className="flex-1 font-semibold text-sm"
                        style={{ color: t.text }}
                      >
                        {p.name}
                      </Text>
                    </Pressable>
                    <Tool
                      name="Settings"
                      label={"Project info for " + p.name}
                      onPress={() => setDetails(details === p.id ? "" : p.id)}
                    />
                    <Tool
                      name="Compose"
                      label={"New chat in " + p.name}
                      onPress={() => choose("", p.id)}
                    />
                    <Tool
                      name={open ? "ChevronDown" : "ChevronRight"}
                      size={12}
                      label={"Toggle " + p.name}
                      onPress={flip}
                    />
                  </View>
                  {details === p.id && (
                    <Text
                      selectable
                      className="px-4 pb-2 text-xs font-sans"
                      style={{ color: t.muted }}
                    >
                      {p.status} · {p.cwd}
                    </Text>
                  )}
                  {open && (
                    <ScrollView
                      nestedScrollEnabled
                      keyboardShouldPersistTaps="handled"
                      className="ml-[18px] pl-[7px] border-l max-h-[330px]"
                      style={{ borderColor: t.composerEdge }}
                    >
                      {rows(chats)}
                    </ScrollView>
                  )}
                </View>
              );
            })}
          {rows(list())}
          {!s.loaded && (
            <Text className="font-sans text-sm p-3" style={{ color: t.muted }}>
              Connecting…
            </Text>
          )}
        </ScrollView>
        {!!s.update && (
          <View
            className="mx-3 mb-2 p-3.5 border rounded-2xl gap-2"
            style={{ backgroundColor: t.raised, borderColor: t.composerEdge }}
          >
            <View className="flex-row items-center gap-2">
              <View
                className="w-9 h-9 rounded-full justify-center items-center"
                style={{ backgroundColor: t.tint }}
              >
                <Icon name="ArrowDown" size={18} />
              </View>
              <View className="flex-1">
                <Text
                  className="font-semibold text-sm"
                  style={{ color: t.bright }}
                >
                  Update available
                </Text>
                <Text className="font-sans text-xs" style={{ color: t.muted }}>
                  Release {s.update} is ready to install
                </Text>
              </View>
              <Tool
                name="X"
                label="Dismiss update"
                onPress={() => s.setUpdate("")}
              />
            </View>
            <Action label="Update now" onPress={() => panel("updates")} />
          </View>
        )}
        {account && (
          <View
            className="mx-3 rounded-xl p-1"
            style={{ backgroundColor: t.raised }}
          >
            <Row
              name="Boxes"
              label="Applications"
              onPress={() => panel("applications")}
            />
            <Row
              name="Settings"
              label="Settings"
              onPress={() => panel("settings")}
            />
            <Row
              name="LogOut"
              label="Log out"
              onPress={() => s.run(s.logout)}
            />
          </View>
        )}
        <Pressable
          accessibilityRole="button"
          accessibilityLabel="Account menu"
          onPress={() => setAccount(!account)}
          className="min-h-[59px] border-t px-[22px] flex-row items-center gap-2.5"
          style={{ borderColor: t.line }}
        >
          <View
            className="h-7 w-7 rounded-full items-center justify-center"
            style={{ backgroundColor: t.surface }}
          >
            <Text className="font-semibold text-xs" style={{ color: t.text }}>
              {email[0]?.toUpperCase()}
            </Text>
            <View
              className="absolute right-0 top-0 h-2 w-2 rounded-full"
              style={{ backgroundColor: s.connected ? t.accent : t.error }}
            />
          </View>
          <Text
            numberOfLines={1}
            className="flex-1 text-[13px] font-sans"
            style={{ color: t.muted }}
          >
            {email}
          </Text>
          <View
            style={{ transform: [{ rotate: account ? "0deg" : "180deg" }] }}
          >
            <Icon name="ChevronDown" size={13} />
          </View>
        </Pressable>
      </View>
      {!desktop && (
        <Pressable
          className="flex-1"
          accessibilityLabel="Dismiss sidebar"
          onPress={close}
        />
      )}
    </View>
  );
}
