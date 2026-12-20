import { SurfaceLauncher } from "@/modules/chat/ui/mobile/surfaces/SurfaceLauncher";
import type { SurfaceLauncherItem } from "@/modules/chat/ui/mobile/surfaces/SurfaceLauncher";
import { useEffect, useState } from "react";
import {
  Linking,
  Platform,
  Pressable,
  ScrollView,
  Text,
  TextInput,
  View,
  useWindowDimensions,
} from "react-native";
import { useExtensionBackendTargets } from "@/modules/applications/hooks/useExtensionBackendTargets";
import type { AppUIExtension } from "@/modules/applications/models/application";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import { Action, Row, Tool, useTheme } from "@/core/ui/mobile/Controls";
import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile";
import { Markdown } from "@/modules/chat/ui/mobile/markdown/Markdown.tsx";
import { ProjectTools } from "@/modules/applications/ui/mobile/ProjectTools";

type Doc = {
  path: string;
  content: string;
  original: string;
  revision: string;
};
type Entry = { name: string; path: string; isDir: boolean };
const absolute = (path: string) =>
  path.startsWith("/workspace/") ? path : "/workspace/" + path;
function Scratch({
  origin,
  route,
  selection,
}: {
  origin: string;
  route: string;
  selection?: { path: string };
}) {
  const { request } = useMobileRemote();
  const t = useTheme();
  const [folder, go] = useState("");
  const [entries, list] = useState<Entry[]>([]);
  const [tabs, update] = useState<Doc[]>([]);
  const [active, select] = useState("");
  const [files, browse] = useState(true);
  const [preview, show] = useState(false);
  const [error, report] = useState("");
  const [busy, wait] = useState(false);
  const [refresh, reload] = useState(0);
  const [discard, confirm] = useState(false);
  const doc = tabs.find((d) => d.path === active);
  const call = (body: object) =>
    request<{ content: string; revision: string; entries: Entry[] }>(
      origin,
      route,
      "POST",
      body,
    );
  function focus(path: string) {
    select(path);
    browse(!path);
    show(false);
    confirm(false);
    report("");
  }
  useEffect(() => {
    let live = true;
    if (!files) return;
    list([]);
    report("");
    call({ list: true, path: absolute(folder) })
      .then((data) => {
        if (!Array.isArray(data?.entries))
          throw Error("Unable to read this folder.");
        if (live) list(data.entries);
      })
      .catch((e) => {
        if (live) report(e.message);
      });
    return () => {
      live = false;
    };
  }, [folder, files, refresh, route]);
  async function open(path: string) {
    if (tabs.some((d) => d.path === path)) {
      focus(path);
      return;
    }
    browse(false);
    wait(true);
    report("");
    try {
      const data = await call({ path: absolute(path) });
      if (
        typeof data?.content !== "string" ||
        typeof data.revision !== "string"
      )
        throw Error("Unable to open this text file.");
      const { content, revision } = data;
      update((old) =>
        old.some((d) => d.path === path)
          ? old
          : [...old, { path, content, original: content, revision }],
      );
      focus(path);
    } catch (e) {
      report((e as Error).message);
    } finally {
      wait(false);
    }
  }
  useEffect(() => {
    if (selection) void open(selection.path);
  }, [selection]);
  function patch(path: string, changes: Partial<Doc>) {
    update((old) =>
      old.map((d) => (d.path === path ? { ...d, ...changes } : d)),
    );
  }
  async function save() {
    if (!doc || busy) return;
    wait(true);
    report("");
    try {
      const data = await call({
        path: absolute(doc.path),
        content: doc.content,
        revision: doc.revision,
        save: true,
      });
      if (typeof data?.revision !== "string")
        throw Error("Save could not be confirmed.");
      patch(doc.path, { revision: data.revision, original: doc.content });
    } catch (e) {
      report((e as Error).message);
    } finally {
      wait(false);
    }
  }
  function close() {
    if (!doc) return;
    if (doc.original !== doc.content && !discard) {
      confirm(true);
      return;
    }
    const rest = tabs.filter((d) => d.path !== active);
    update(rest);
    focus(rest[rest.length - 1]?.path || "");
  }
  return (
    <View style={{ flex: 1 }}>
      <View
        className="flex-row items-center border-b px-2"
        style={{ borderColor: t.line }}
      >
        <Tool
          label="Files"
          name="Folder"
          onPress={() => {
            browse(!files || !doc);
            confirm(false);
          }}
        />
        <ScrollView
          horizontal
          showsHorizontalScrollIndicator={false}
          style={{ flex: 1 }}
        >
          {tabs.map((d) => (
            <Pressable
              accessibilityRole="tab"
              accessibilityState={{ selected: d === doc && !files }}
              key={d.path}
              onPress={() => focus(d.path)}
              className="px-3 h-10 justify-center"
              style={{
                backgroundColor: d === doc && !files ? t.tint : undefined,
              }}
            >
              <Text className="font-medium text-xs" style={{ color: t.text }}>
                {d.path.split("/").pop()}
                {d.content !== d.original ? " •" : ""}
              </Text>
            </Pressable>
          ))}
        </ScrollView>
        {files ? (
          <Tool
            name="RotateCcw"
            label="Refresh files"
            onPress={() => reload((n) => n + 1)}
          />
        ) : (
          doc && (
            <Tool disabled={busy} name="X" label="Close file" onPress={close} />
          )
        )}
      </View>
      {!!error && (
        <Text selectable style={{ color: t.error, padding: 12 }}>
          {error}
        </Text>
      )}
      {busy && <Text style={{ color: t.muted, padding: 10 }}>Working…</Text>}
      {files ? (
        <ScrollView className="px-2">
          <Row
            name={folder ? "ArrowLeft" : "Folder"}
            label={"/workspace/" + folder}
            onPress={() => go(folder.split("/").slice(0, -1).join("/"))}
          />
          {entries.map((e) => (
            <Row
              key={e.path}
              name={e.isDir ? "Folder" : "Code"}
              label={e.name}
              onPress={() => (e.isDir ? go(e.path) : void open(e.path))}
            />
          ))}
        </ScrollView>
      ) : doc ? (
        <>
          <View className="flex-row items-center px-3 py-1 gap-2">
            <Text
              numberOfLines={1}
              ellipsizeMode="head"
              className="flex-1 text-xs font-sans"
              style={{ color: t.muted }}
            >
              {doc.path}
            </Text>
            {/\.md(x|own)?$|\.markdown$/i.test(doc.path) && (
              <Pressable
                accessibilityRole="button"
                onPress={() => show(!preview)}
              >
                <Text style={{ color: t.link }}>
                  {preview ? "Edit" : "Preview"}
                </Text>
              </Pressable>
            )}
            <Action
              label="Save"
              disabled={busy || doc.content === doc.original}
              onPress={save}
            />
          </View>
          {discard && (
            <View className="flex-row justify-end">
              <Row name="X" label="Cancel" onPress={() => confirm(false)} />
              <Row name="Check" label="Discard changes" onPress={close} />
            </View>
          )}
          {preview ? (
            <ScrollView className="px-4">
              <Markdown>{doc.content}</Markdown>
            </ScrollView>
          ) : (
            <TextInput
              key={active}
              accessibilityLabel="File contents"
              multiline
              autoCorrect={false}
              autoCapitalize="none"
              spellCheck={false}
              value={doc.content}
              onChangeText={(content) => {
                confirm(false);
                patch(active, { content });
              }}
              style={{
                flex: 1,
                padding: 14,
                color: t.text,
                backgroundColor: t.canvas,
                fontFamily: Platform.OS === "ios" ? "Menlo" : "monospace",
                fontSize: 13,
                lineHeight: 21,
                textAlignVertical: "top",
              }}
            />
          )}
        </>
      ) : (
        <Row name="Folder" label="Browse files" onPress={() => browse(true)} />
      )}
    </View>
  );
}

function projectURL(
  ext: AppUIExtension,
  slug: string | undefined,
  origin: string,
) {
  const label = ext.application.web?.subdomain;
  if (
    !slug ||
    !label ||
    ![slug, label].every((v) => /^[a-z0-9][a-z0-9-]*$/.test(v))
  )
    return;
  const url = new URL(origin);
  url.hostname = label + "--" + slug + "." + url.hostname;
  return url.href;
}
export function AppDrawer({
  state: s,
  apps,
  surfaces,
  id,
  launch,
}: {
  state: WorkspaceState;
  apps: AppUIExtension[];
  surfaces: SurfaceLauncherItem[];
  id: string;
  launch: (id: string) => void;
}) {
  const t = useTheme();
  const { width } = useWindowDimensions();
  const launcher = id === "launcher";
  const docked = width >= (launcher ? 768 : 1100);
  const ext = apps.find((e) => e.application.id === id);
  const ExtensionBackendTargets = useExtensionBackendTargets();
  const scratch = apps.find((e) => e.application.id === "scratch-tab");
  const backends =
    scratch?.backends?.filter(
      (b) => b.scope === "global" || b.projectId === s.projectId,
    ) ?? [];
  const route =
    s.projectId && backends.length
      ? new ExtensionBackendTargets("scratch-tab", backends).url("file", {
          projectId: s.projectId,
        })
      : "";
  const [editors, setEditors] = useState<
    Record<string, { path: string } | undefined>
  >({});
  const editing = id === "scratch-tab";
  const key = route + "#" + s.projectId;
  useEffect(() => {
    if (editing && route)
      setEditors((old) => (key in old ? old : { ...old, [key]: undefined }));
  }, [editing, key]);
  const url =
    ext &&
    projectURL(
      ext,
      s.projects.find((p) => p.id === s.projectId)?.slug,
      s.origin,
    );
  return (
    <View
      style={{
        display: id ? "flex" : "none",
        position: docked ? "relative" : "absolute",
        top: 0,
        bottom: 0,
        right: 0,
        width: docked ? (launcher ? 352 : Math.min(620, width * 0.43)) : "100%",
        backgroundColor: t.canvas,
        borderLeftWidth: 1,
        borderColor: t.line,
        zIndex: 20,
      }}
    >
      {launcher ? (
        <SurfaceLauncher
          surfaces={surfaces}
          onOpen={launch}
          onClose={() => launch("")}
        />
      ) : (
        <View
          className="flex-row items-center border-b px-3 min-h-14 gap-2"
          style={{ borderColor: t.line }}
        >
          <Tool
            name="Boxes"
            label="Show surfaces"
            disabled={!surfaces.length}
            onPress={() => launch("launcher")}
          />
          <Text
            className="flex-1 font-semibold text-sm"
            style={{ color: t.bright }}
          >
            {ext?.application.name || "Applications"}
          </Text>
          <Tool name="X" label="Back to chat" onPress={() => launch("")} />
        </View>
      )}
      {Object.keys(editors).map((k) => (
        <View
          key={k}
          style={{
            flex: 1,
            display: editing && route && k === key ? "flex" : "none",
          }}
        >
          <Scratch
            route={k.split("#")[0]}
            origin={s.origin}
            selection={editors[k]}
          />
        </View>
      ))}
      {!launcher &&
        (editing
          ? !route && (
              <Text style={{ padding: 16, color: t.muted }}>
                Open a project with a running Scratch Tab backend.
              </Text>
            )
          : !!id && (
              <ScrollView className="px-3 pt-2">
                {ext && (
                  <>
                    {url && (
                      <Row
                        name="Globe"
                        label={"Open " + ext.application.name + " in browser"}
                        onPress={() => {
                          if (Platform.OS === "web")
                            window.open(url, "_blank", "noopener,noreferrer");
                          else
                            void Linking.openURL(url).catch((e) =>
                              s.setError(e.message),
                            );
                        }}
                      />
                    )}
                    {id === "file-manager" || id === "project-browser" ? (
                      <ProjectTools
                        key={id + s.projectId}
                        state={s}
                        app={id === "file-manager" ? "files" : "browser-lab"}
                        openFile={
                          route
                            ? (path) => {
                                setEditors((old) => ({
                                  ...old,
                                  [key]: { path },
                                }));
                                launch("scratch-tab");
                              }
                            : undefined
                        }
                      />
                    ) : (
                      !url && (
                        <Text style={{ color: t.muted, padding: 12 }}>
                          This extension has no native view or project web
                          address. Open it in Remote on desktop.
                        </Text>
                      )
                    )}
                  </>
                )}
              </ScrollView>
            ))}
    </View>
  );
}
