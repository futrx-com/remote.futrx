import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { useNow } from "@/core/hooks/useNow.ts";
import { Loader } from "@/core/ui/icons.tsx";
import { ProjectBadge } from "@/modules/projects/ui/ProjectBadge.tsx";
import { ProviderIcon } from "@/core/ui/ProviderIcon.tsx";

/**
 * Running and unread chats stay visible above the sidebar groups. The server moves `lastMessageAt` when a
 * prompt is sent and again only when the run ends, so while a chat is running
 * that timestamp is when the work started.
 */
export function RunningChats({
  chats,
  projects,
  activeChatId,
  onSelectChat,
}: {
  chats: ChatMeta[];
  projects: ReadonlyMap<string, ProjectMeta>;
  activeChatId: string | null;
  onSelectChat: (chatId: string) => void;
}) {
  const { turnPresentationService } = useTurnPresentation();
  const now = useNow(chats.some((chat) => chat.running));
  if (chats.length === 0) return null;
  return (
    <section aria-label="Running and unread chats" class="space-y-1 pt-3">
      {chats.map((chat) => {
        const project = chat.projectId
          ? projects.get(chat.projectId)
          : undefined;
        return (
          <button
            key={chat.id}
            type="button"
            onClick={() => onSelectChat(chat.id)}
            aria-current={chat.id === activeChatId ? "page" : undefined}
            class={`pressable turn-enter block w-full rounded-md px-2 py-1.5 text-left
                    ${chat.id === activeChatId ? "bg-tint-strong" : "bg-tint hover:bg-tint-strong"}`}
          >
            <span class="flex items-center gap-1.5">
              {project && (
                <ProjectBadge
                  id={project.id}
                  name={project.name}
                  class="!h-4 !w-4 !text-[8px]"
                />
              )}
              <span class="min-w-0 flex-1 truncate text-[12px] text-ink-300">
                {project?.name ?? "No project"}
              </span>
              {chat.running && (
                <Loader
                  class="h-3 w-3 flex-none motion-safe:animate-spin text-accent-blue"
                  aria-hidden="true"
                />
              )}
              <span class="flex-none text-[12px] font-medium tabular-nums text-accent-blue">
                {chat.running
                  ? `Working${chat.lastMessageAt ? ` ${turnPresentationService.duration(now - chat.lastMessageAt)}` : ""}`
                  : "Unread"}
              </span>
            </span>
            <span class="mt-0.5 flex items-center gap-2">
              <span
                dir="auto"
                class="min-w-0 flex-1 truncate text-[13px] text-ink-100"
              >
                {chat.title || "Untitled"}
              </span>
              <ProviderIcon
                provider={chat.provider || "codex"}
                class="h-3 w-3 text-ink-400"
              />
            </span>
          </button>
        );
      })}
    </section>
  );
}
