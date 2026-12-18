import type { SyntheticEvent } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/useWorkspaceContext.ts";
import { useChatOperations } from "@/modules/chat/hooks/useChatOperations.ts";
import { chatTitleState } from "@/modules/workspace/services/chatTitleState.ts";

export function useWorkspaceCommands() {
  const chatOperations = useChatOperations();
  const workspace = useWorkspaceContext();
  const confirm = useConfirm();

  function newProject() {
    workspace.openCreateProject();
  }

  async function newChatInProject(projectId?: string) {
    try {
      await workspace.createChat(projectId);
    } catch (error) {
      alert("create chat failed: " + (error as Error).message);
    }
  }

  async function deleteChat(chat: ChatMeta, event: SyntheticEvent) {
    event.stopPropagation();
    await confirm({
      title: "Delete chat",
      description: "This action cannot be undone.",
      message: `"${chat.title || "Untitled chat"}" and its full message history will be permanently removed.`,
      confirmLabel: "Delete chat",
      pendingLabel: "Deleting\u2026",
      action: () => workspace.deleteChat(chat.id),
    });
  }

  async function toggleChatUnread(chat: ChatMeta, event: SyntheticEvent) {
    event.stopPropagation();
    const unread = (chat.lastMessageAt || 0) > (chat.lastReadAt || 0);
    try {
      if (unread) await chatOperations.markRead(chat.id);
      else await chatOperations.markUnread(chat.id);
    } catch (error) {
      alert("read state update failed: " + (error as Error).message);
    }
  }

  async function forkChat(chat: ChatMeta, event: SyntheticEvent) {
    event.stopPropagation();
    try {
      await workspace.forkChat(chat.id);
    } catch (error) {
      alert("fork failed: " + (error as Error).message);
    }
  }

  async function renameChat(chat: ChatMeta, input: string) {
    const title = chatTitleState.rename(input, chat.title);
    if (!title) return;
    try {
      await workspace.renameChat(chat.id, title);
    } catch (error) {
      alert("rename failed: " + (error as Error).message);
    }
  }

  async function reorderProjects(projectIds: string[]) {
    try {
      await workspace.reorderProjects(projectIds);
    } catch (error) {
      alert("reorder failed: " + (error as Error).message);
    }
  }

  return {
    newProject,
    newChatInProject,
    deleteChat,
    toggleChatUnread,
    forkChat,
    renameChat,
    reorderProjects,
  };
}
