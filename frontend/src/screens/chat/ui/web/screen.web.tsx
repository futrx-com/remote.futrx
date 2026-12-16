import { ChatContainer } from "@/modules/chat/ui/web/ChatContainer.web.tsx";
import { useWorkspaceContext } from "@/modules/workspace/hooks/web/useWorkspaceContext.web.ts";
import { useWorkspaceCommands } from "@/modules/workspace/hooks/web/useWorkspaceCommands.web.ts";
import { ChatSkeleton } from "@/modules/chat/ui/web/ChatSkeleton.web.tsx";
import { NoChatSelected } from "@/modules/workspace/ui/web/layout/NoChatSelected.web.tsx";

/** `/`, `/chats/:chatId`, and any address the workspace does not know. */
export function ChatPage() {
  const workspace = useWorkspaceContext();
  const commands = useWorkspaceCommands();
  // Two moments where there is no chat to render but one is still coming: the
  // snapshot has not landed, or it has and the initial-chat effect has not run
  // its pick yet. Both would otherwise flash the "Create your first project"
  // pitch at someone who already has projects.
  const chatPending =
    !workspace.loaded || (!workspace.activeChat && workspace.chats.length > 0);

  if (workspace.activeChat) {
    return (
      <ChatContainer
        key={workspace.activeChat.id}
        chat={workspace.activeChat}
        projects={workspace.projects}
        onHamburger={workspace.openSidebar}
      />
    );
  }
  if (chatPending) return <ChatSkeleton onHamburger={workspace.openSidebar} />;
  return (
    <NoChatSelected
      hasProjects={workspace.projects.length > 0}
      onNewProject={commands.newProject}
      onNewChat={() => commands.newChatInProject(undefined)}
      onHamburger={workspace.openSidebar}
    />
  );
}
