import { useDisableNativePush } from "@/modules/notifications/hooks/useDisableNativePush";
import { useEffect, useRef, useState } from "react";
import { ApiError } from "@/core/errors/apiError";
import {
  request,
  RequestError,
  serverOrigin,
} from "@/core/services/mobileRemoteService.mobile";
import type { AppUIExtension } from "@/modules/applications/models/application";
import { useWorkspaceExtensions } from "@/modules/applications/hooks/useWorkspaceExtensions";
import { useChat } from "@/modules/chat/hooks/useChat";
import { useChatReadMarker } from "@/modules/chat/hooks/useChatReadMarker";
import { useMobileChatAgent } from "@/modules/chat/hooks/useMobileChatAgent";
import type { ChatMeta } from "@/modules/chat/models/chat";
import { useChatOperations } from "@/modules/chat/hooks/useChatOperations";
import { useProjectOperations } from "@/modules/projects/hooks/useProjectOperations";
import { useUpdateStatus } from "@/modules/server/hooks/useUpdateStatus";
import { useUserSettings } from "@/modules/settings/hooks/useUserSettings";
import type { AppearanceTheme } from "@/modules/settings/models/settings";
import { useWorkspaceData } from "@/modules/workspace/hooks/useWorkspaceData";

type Session = { email: string; isAdmin: boolean; authenticated: boolean };
export function useWorkspace(url: string, disconnect: () => void) {
  const chatOperations = useChatOperations();
  const { attachments } = chatOperations;
  const projectOperations = useProjectOperations();
  const loadExtensions = useWorkspaceExtensions();
  const loadUpdateStatus = useUpdateStatus();
  const disablePush = useDisableNativePush();
  const { origin, pathname } = new URL(url);
  // Set during render so it is in place before any shared hook's first request.
  serverOrigin.set(origin);
  const [session, setSession] = useState<Session>();
  const [extensions, setExtensions] = useState<AppUIExtension[]>([]);
  const userSettings = useUserSettings(true);
  const preferences = userSettings.settings;
  const mode = preferences.appearance.theme;
  const changeTheme = (theme: string) =>
    userSettings.setTheme(theme as AppearanceTheme);
  const { projects, chats, loaded, connected, seedChat, seedProject } =
    useWorkspaceData(true);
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
  const key = active || "new-" + (projectId || "");
  const draft = drafts[key] ?? "";
  function setDraft(text: string) {
    setDrafts((all) => ({ ...all, [key]: text }));
  }
  function fail(reason: unknown) {
    if (
      (reason instanceof ApiError || reason instanceof RequestError) &&
      reason.status === 401
    ) {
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
    request<Session>(origin, "/auth/me")
      .then((user) => {
        if (!live) return;
        if (!user.authenticated) {
          disconnect();
          return;
        }
        setSession(user);
        if (user.isAdmin)
          loadUpdateStatus()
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
  }, [origin, loadUpdateStatus]);
  const [extensionsRevision, setExtensionsRevision] = useState(0);
  useEffect(() => {
    let live = true;
    loadExtensions()
      .then((list) => {
        if (live && Array.isArray(list)) setExtensions(list);
      })
      .catch((error) => {
        if (live) fail(error);
      });
    return () => {
      live = false;
    };
  }, [origin, extensionsRevision, loadExtensions]);
  function open(id: string, project?: string) {
    setError("");
    setProject(project);
    select(id);
  }

  const pending = useRef<{ id: string; text: string } | null>(null);
  const thread = useChat(active ?? "", {
    revision,
    restoreCanceledPrompt(id, text) {
      setDrafts((all) => (all[id]?.trim() ? all : { ...all, [id]: text }));
    },
  });
  const activeThread = !!active && thread.meta?.id === active;
  const running = activeThread && thread.status === "streaming";

  const agent = useMobileChatAgent({
    userId: session?.email || "anonymous",
    chat,
    loadedMeta: activeThread ? thread.meta : null,
    projectId,
    running,
    settings: preferences,
    setChatSettings: userSettings.setChatSettings,
    patchChat: patch,
    onError: fail,
  });

  useChatReadMarker({
    chatId: active ?? "",
    eventCount: activeThread ? thread.eventCount : 0,
    status: activeThread ? thread.status : "loading",
  });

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
    const row = await chatOperations.create(agent.chatInput());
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
    if (!id) return;
    const row = await chatOperations.update(id, body);
    seedChat(row);
  }
  async function rewind(t: number, text: string) {
    await thread.rewind(t);
    setDraft(text);
  }
  async function forkChat(id: string) {
    const row = await chatOperations.fork(id);
    seedChat(row);
    open(row.id);
  }
  async function toggleChatUnread(chat: ChatMeta) {
    const unread = (chat.lastMessageAt || 0) > (chat.lastReadAt || 0);
    seedChat(
      unread
        ? await chatOperations.markRead(chat.id)
        : await chatOperations.markUnread(chat.id),
    );
  }
  async function addProject(name: string) {
    const row = await projectOperations.create(name);
    seedProject(row);
    open("", row.id);
  }
  async function logout() {
    if (session?.email) await disablePush(origin, session.email);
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
    deleteProject: async (id: string) =>
      void (await projectOperations.delete(id)),
    deleteChat: async (id: string) => void (await chatOperations.delete(id)),
    forkChat,
    toggleChatUnread,
    extensions,
    refreshExtensions: () => setExtensionsRevision((revision) => revision + 1),
    mode,
    changeTheme,
    userSettings,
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
    hasNewer: activeThread && thread.hasNewer,
    loadNewer: thread.loadNewer,
    showAround: thread.showAround,
    returnToLatest: thread.returnToLatest,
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
    error: error || userSettings.error || (active ? thread.error : null),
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
