import { useWorkspaceData } from "@/modules/workspace/hooks/useWorkspaceData";
import { useChat } from "@/modules/chat/hooks/useChat";
import type { UserSettings } from "@/modules/settings/models/settings";
import type { AppUIExtension } from "@/modules/applications/models/application";
import { chatAttachmentService as attachments } from "@/modules/chat/services/chatAttachmentService";
import { useEffect, useRef, useState } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat";
import type { ProjectMeta } from "@/modules/projects/models/project";
import { useMobileChatAgent } from "@/modules/chat/hooks/mobile/useMobileChatAgent";
import { DEFAULT_USER_SETTINGS } from "@/modules/settings/constants/settings";
import { normalizeUserSettings } from "@/modules/settings/services/userSettingsNormalizer";
import type { SelfUpdateStatus } from "@/modules/server/models/selfUpdate";
import {
  request,
  RequestError,
} from "@/core/services/mobile/mobileRemoteService";

type Session = { email: string; isAdmin: boolean; authenticated: boolean };
export function useWorkspace(url: string, disconnect: () => void) {
  const { origin, pathname } = new URL(url);
  const [session, setSession] = useState<Session>();
  const [extensions, setExtensions] = useState<AppUIExtension[]>([]);
  const [preferences, setPreferences] = useState<UserSettings>(
    DEFAULT_USER_SETTINGS,
  );
  const [mode, setMode] = useState("dark");
  async function changeTheme(theme: string) {
    await request(origin, "/api/me/settings", "PATCH", {
      appearance: { theme },
    });
    setMode(theme);
  }
  const { projects, chats, loaded, connected, seedChat, seedProject } =
    useWorkspaceData(true, origin);
  const [active, select] = useState<string | undefined>(
    pathname.startsWith("/chats/") ? pathname.split("/")[2] : undefined,
  );
  const [project, setProject] = useState<string>();
  const [revision, reload] = useState(0);
  const [error, setError] = useState("");
  const [update, setUpdate] = useState("");
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const chat = chats.find((c) => c.id === active);
  const lastKnownChat = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (!loaded) return;
    if (active === undefined) {
      const newest = chats.reduce<ChatMeta | undefined>(
        (latest, candidate) =>
          !latest || candidate.lastMessageAt > latest.lastMessageAt
            ? candidate
            : latest,
        undefined,
      );
      select(newest?.id ?? "");
    } else if (active && !chat && lastKnownChat.current === active) {
      select("");
    }
    lastKnownChat.current = chat?.id;
  }, [active, chat, chats, loaded]);
  const projectId = active ? chat?.projectId : project;
  const [expanded, toggle] = useState<Record<string, boolean>>({});
  useEffect(() => {
    if (projectId) toggle((old) => ({ ...old, [projectId]: true }));
  }, [projectId]);
  const key = active || "new-" + (projectId || "");
  const draft = drafts[key] ?? "";
  function setDraft(text: string) {
    setDrafts((all) => ({ ...all, [key]: text }));
  }
  function fail(reason: unknown) {
    if (reason instanceof RequestError && reason.status === 401) {
      disconnect();
      return;
    }
    setError(
      reason instanceof Error ? reason.message : "Could not connect to Remote.",
    );
  }
  async function run(action: () => Promise<void>) {
    if (busy) return;
    setBusy(true);
    setError("");
    try {
      await action();
    } catch (e) {
      fail(e);
    } finally {
      setBusy(false);
    }
  }
  useEffect(() => {
    let live = true;
    request<AppUIExtension[]>(origin, "/api/applications/ui")
      .then((list) => {
        if (live && Array.isArray(list)) setExtensions(list);
      })
      .catch(fail);
    request<UserSettings>(origin, "/api/me/settings")
      .then((data) => {
        if (live && data) {
          setPreferences(normalizeUserSettings(data));
          if (data.appearance) setMode(data.appearance.theme);
        }
      })
      .catch(fail);
    request<Session>(origin, "/auth/me")
      .then((user) => {
        if (!live) return;
        if (!user.authenticated) {
          disconnect();
          return;
        }
        setSession(user);
        if (user.isAdmin)
          request<SelfUpdateStatus>(origin, "/api/admin/update/status")
            .then((status) => {
              if (live && status.lastCheck?.updateAvailable)
                setUpdate(status.lastCheck.latestTag || "");
            })
            .catch(() => {});
      })
      .catch(fail);
    return () => {
      live = false;
    };
  }, [origin]);
  function open(id: string, project?: string) {
    setError("");
    setProject(project);
    select(id);
  }

  const pending = useRef<{ id: string; text: string } | null>(null);
  const thread = useChat(active ?? "", {
    origin,
    revision,
    restoreCanceledPrompt(id, text) {
      setDrafts((all) => (all[id]?.trim() ? all : { ...all, [id]: text }));
    },
  });
  const activeThread = !!active && thread.meta?.id === active;
  const running = activeThread && thread.status === "streaming";

  const agent = useMobileChatAgent({
    origin,
    chat,
    loadedMeta: activeThread ? thread.meta : null,
    projectId,
    running,
    settings: preferences,
    setSettings: setPreferences,
    patchChat: patch,
    onError: fail,
  });

  useEffect(() => {
    if (!activeThread) return;
    void request(
      origin,
      "/api/chats/" + encodeURIComponent(active) + "/read",
      "POST",
      {},
    ).catch(() => {});
  }, [origin, active, activeThread]);

  useEffect(() => {
    const next = pending.current;
    if (!next) return;
    if (next.id !== active) {
      pending.current = null;
      return;
    }
    if (!thread.sendPrompt(next.text)) return;
    pending.current = null;
    setDrafts((all) =>
      all[next.id] === next.text ? { ...all, [next.id]: "" } : all,
    );
  }, [active, thread.sendPrompt, thread.canSendPrompt]);

  async function create() {
    const row = await request<ChatMeta>(
      origin,
      "/api/chats",
      "POST",
      agent.chatInput(),
    );
    seedChat(row);
    open(row.id);
    return row;
  }
  async function send() {
    if (running) {
      thread.cancel();
      return;
    }
    if (!draft.trim()) return;
    if (!active) {
      const row = await create();
      pending.current = { id: row.id, text: draft };
      setDrafts((all) => ({ ...all, [key]: "", [row.id]: draft }));
      return;
    }
    if (!thread.sendPrompt(draft))
      throw Error("Waiting for the chat connection.");
    setDraft("");
  }
  async function patch(body: Partial<ChatMeta>, id = active) {
    const row = await request<ChatMeta>(
      origin,
      "/api/chats/" + id,
      "PATCH",
      body,
    );
    seedChat(row);
  }
  async function rewind(t: number, text: string) {
    await thread.rewind(t);
    setDraft(text);
  }
  async function addProject(name: string) {
    const row = await request<ProjectMeta>(origin, "/api/projects", "POST", {
      name,
    });
    seedProject(row);
    open("", row.id);
  }
  async function logout() {
    await request(origin, "/auth/logout", "POST", {});
    disconnect();
  }
  function attach(id: string, path: string) {
    setDrafts((all) => {
      const current = all[id] ?? draft;
      const existing = attachments.parseAttachedPaths(current);
      return {
        ...all,
        [key]: "",
        [id]: attachments.promptWithAttachments(existing.message, [
          ...existing.paths,
          path,
        ]),
      };
    });
  }
  return {
    expanded,
    toggle,
    extensions,
    mode,
    changeTheme,
    attach,
    respond: thread.respondInteraction,
    origin,
    session,
    projects,
    chats,
    chat,
    active,
    projectId,
    connected,
    loaded,
    ready: activeThread && thread.connected,
    blocks: activeThread ? thread.blocks : [],
    before: activeThread && thread.hasOlder,
    older: thread.loadOlder,
    running,
    open,
    send,
    draft,
    setDraft,
    create,
    addProject,
    logout,
    run,
    busy,
    error: error || (active ? thread.error : null),
    setError,
    ...agent,
    rewind,
    patch,
    update,
    setUpdate,
    retry: () => reload((n) => n + 1),
  };
}
export type WorkspaceState = ReturnType<typeof useWorkspace>;
