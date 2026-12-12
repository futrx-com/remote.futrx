import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";

class WorkspaceNavigationService {
  /** Where "New chat" goes: the project in front of the user, else the one
   *  used most recently, else any usable one. Undefined means no project. */
  newChatProjectId(
    chats: ChatMeta[],
    projects: ProjectMeta[],
    activeChatId: string | null,
  ): string | undefined {
    const usable = new Set(
      projects
        .filter((project) => project.status !== "provisioning")
        .map((project) => project.id),
    );
    const active = chats.find((chat) => chat.id === activeChatId);
    if (active) {
      if (!active.projectId) return undefined;
      if (usable.has(active.projectId)) return active.projectId;
    }
    const recent = [...chats]
      .sort((left, right) => right.lastMessageAt - left.lastMessageAt)
      .find((chat) => chat.projectId && usable.has(chat.projectId));
    return (
      recent?.projectId ??
      projects.find((project) => usable.has(project.id))?.id
    );
  }
}

export const workspaceNavigationService = new WorkspaceNavigationService();
