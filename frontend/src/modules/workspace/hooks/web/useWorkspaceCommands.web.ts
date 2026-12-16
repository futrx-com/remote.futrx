import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import { useConfirm } from "@/core/hooks/web/useConfirm.web.ts";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { chatService } from "@/modules/chat/services/web/chatService.web.ts";
import { chatTitleState } from "@/modules/workspace/services/web/chatTitleState.web.ts";

export function useWorkspaceCommands() {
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

  async function deleteChat(chat: ChatMeta, event: Event) {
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

  async function toggleChatUnread(chat: ChatMeta, event: Event) {
    event.stopPropagation();
    const unread = (chat.lastMessageAt || 0) > (chat.lastReadAt || 0);
    try {
      if (unread) await chatService.markRead(chat.id);
      else await chatService.markUnread(chat.id);
    } catch (error) {
      alert("read state update failed: " + (error as Error).message);
    }
  }

  async function forkChat(chat: ChatMeta, event: Event) {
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
