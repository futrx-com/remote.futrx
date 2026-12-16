import { useEffect, useState } from "react";
import { Platform, TextInput, Text, View } from "react-native";
import { Row, useTheme } from "@/core/ui/mobile/Controls";
import { useMobileRemote } from "@/core/hooks/mobile/useMobileRemote";
import type { WorkspaceState } from "@/modules/workspace/hooks/mobile/useMobileWorkspace";

type Entry = { name: string; path: string; isDir: boolean; size: number };
type Tab = { id: string; title: string; url: string };

export function ProjectTools({
  state: s,
  app,
  openFile,
}: {
  state: WorkspaceState;
  openFile?: (path: string) => void;
  app: "files" | "browser-lab";
}) {
  const { endpoint } = useMobileRemote();
  const t = useTheme();
  const slug = s.projects.find((p) => p.id === s.projectId)?.slug;
  const [path, go] = useState("");
  const [query, search] = useState("");
  const [entries, setEntries] = useState<Entry[]>([]);
  const [tabs, setTabs] = useState<Tab[]>([]);
  const [message, setMessage] = useState("");
  const [revision, reload] = useState(0);
  useEffect(() => {
    if (!slug || !/^[a-z0-9][a-z0-9-]*$/.test(slug)) return;
    let live = true;
    async function load() {
      const host = app + "--" + slug;
      const url = new URL(s.origin);
      url.hostname = host + "." + url.hostname;
      const route =
        app === "browser-lab"
          ? "/api/tabs"
          : query
            ? "/api/search?q=" + encodeURIComponent(query)
            : "/api/list?path=" + encodeURIComponent(path);
      const address =
        Platform.OS === "web"
          ? endpoint(s.origin, "/tools/" + host + route)
          : url.origin + route;
      const response = await fetch(address, {
        credentials: "include",
        redirect: "error",
      });
      if (!response.ok)
        throw Error("Application unavailable (" + response.status + ").");
      const data = await response.json();
      if (!live) return;
      if (app === "files") {
        setEntries(data.entries ?? []);
        setMessage(data.entries?.length ? "" : "No files found.");
      } else {
        setTabs(data);
        setMessage(data.length ? "" : "No open tabs.");
      }
    }
    setMessage("Loading…");
    const timer = setTimeout(
      () =>
        void load().catch((e) => {
          if (live) setMessage(e.message);
        }),
      query ? 240 : 0,
    );
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [slug, app, s.origin, path, query, revision]);
  if (!slug)
    return (
      <Text style={{ color: t.muted }}>
        Open a project chat to use this application.
      </Text>
    );
  return (
    <View className="gap-2">
      <Row
        label="Refresh"
        name="RotateCcw"
        onPress={() => reload((n) => n + 1)}
      />
      {app === "files" && (
        <>
          <TextInput
            className="font-sans rounded-lg text-base h-11 px-3"
            style={{ backgroundColor: t.surface, color: t.text }}
            accessibilityLabel="Search files"
            placeholder="Search files"
            placeholderTextColor={t.subtle}
            value={query}
            onChangeText={search}
          />
          {!!path && (
            <Row
              label={path}
              name="ArrowLeft"
              onPress={() => {
                go(path.split("/").slice(0, -1).join("/"));
                search("");
              }}
            />
          )}
        </>
      )}
      {message ? (
        <Text className="font-sans text-sm" style={{ color: t.muted }}>
          {message}
        </Text>
      ) : (
        <>
          {entries.map((entry) =>
            entry.isDir ? (
              <Row
                key={entry.path}
                name="Folder"
                label={entry.name}
                onPress={() => {
                  go(entry.path);
                  search("");
                }}
              />
            ) : openFile ? (
              <Row
                key={entry.path}
                name="Code"
                label={entry.name}
                onPress={() => openFile(entry.path)}
              />
            ) : (
              <View
                className="p-3 rounded-lg"
                style={{ backgroundColor: t.surface }}
                key={entry.path}
              >
                <Text
                  selectable
                  className="font-medium text-sm"
                  style={{ color: t.text }}
                >
                  {entry.name}
                </Text>
                <Text
                  selectable
                  className="font-sans text-xs"
                  style={{ color: t.muted }}
                >
                  {entry.path} · {entry.size} bytes
                </Text>
              </View>
            ),
          )}
          {tabs.map((tab) => (
            <View
              key={tab.id}
              className="rounded-xl p-4 gap-1"
              style={{ backgroundColor: t.surface }}
            >
              <Text className="font-medium text-sm" style={{ color: t.text }}>
                {tab.title}
              </Text>
              <Text
                selectable
                className="text-xs font-sans"
                style={{ color: t.muted }}
              >
                {tab.url}
              </Text>
            </View>
          ))}
        </>
      )}
    </View>
  );
}
