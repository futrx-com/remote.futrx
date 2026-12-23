import { useState } from "react";
import { ScrollView } from "react-native";
import { Div, Button, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import {
  ChatRow,
  type ChatActions,
} from "@/modules/workspace/ui/mobile/ChatRow";
import { ProjectIcon } from "@/core/ui/mobile/ProjectIcon";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions";
import { ExtensionSlot } from "@/modules/applications/ui/mobile/ExtensionSlot";
import { ProjectStatusDot } from "@/modules/projects/ui/mobile/ProjectStatusDot";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions";
import type { ChatMeta } from "@/modules/chat/models/chat";
import type { ProjectMeta } from "@/modules/projects/models/project";

const CHATS_PER_PROJECT = 5;
const CHATS_PAGE = 20;

const projectActionClass =
  "grid h-7 w-7 max-md:h-11 max-md:w-11 place-items-center rounded-lg text-ink-400 hover:bg-tint-strong";

export function ProjectGroup({
  project,
  chats,
  activeChatId,
  collapsed,
  onToggle,
  onNewChat,
  onOpenContainer,
  actions,
}: {
  project: ProjectMeta;
  chats: ChatMeta[];
  activeChatId: string | null;
  collapsed: boolean;
  onToggle: () => void;
  onNewChat: () => void;
  onOpenContainer: () => void;
  actions: ChatActions;
}) {
  const canCreateChat =
    useEffectivePermissions(project.id)["chats.project.create"] === true;
  const provisioning = project.status === "provisioning";
  const needsAttention = (chat: ChatMeta) =>
    chat.running ||
    (chat.id !== activeChatId &&
      (chat.lastMessageAt || 0) > (chat.lastReadAt || 0));
  const hasActivity = chats.some(needsAttention);
  const [limit, setLimit] = useState(CHATS_PER_PROJECT);
  const shown = chats.filter(
    (chat, index) =>
      index < limit || chat.id === activeChatId || needsAttention(chat),
  );
  const remaining = chats.length - shown.length;

  return (
    <Div>
      <Div className="flex min-h-9 max-md:min-h-11 items-center rounded-lg hover:bg-tint">
        <Button
          onClick={onToggle}
          aria-expanded={!collapsed}
          label={`${collapsed ? "Expand" : "Collapse"} ${project.name}`}
          className="flex min-w-0 flex-1 items-center gap-3 self-stretch rounded-lg px-2.5 py-1"
        >
          <ProjectIcon />
          <Span className="min-w-0 flex-1 truncate text-sm font-semibold text-ink-100">
            {project.name}
          </Span>
          {(provisioning ||
            (!project.errorMsg &&
              (project.status === "error" ||
                project.status === "missing"))) && (
            <ProjectStatusDot status={project.status} />
          )}
          {hasActivity && collapsed && (
            <Div className="h-1.5 w-1.5 rounded-full bg-accent-blue" />
          )}
        </Button>
        <ExtensionSlot
          name={EXTENSION_SLOTS.projectRowActions}
          projectId={project.id}
          projectName={project.name}
        />
        <Button
          onClick={onOpenContainer}
          label={`Open container info for ${project.name}`}
          className={projectActionClass}
        >
          <Ico name="Settings" className="h-3.5 w-3.5" />
        </Button>
        <Button
          onClick={onNewChat}
          disabled={provisioning || !canCreateChat}
          label={`New chat in ${project.name}`}
          className={projectActionClass}
        >
          <Ico name="Compose" className="h-3.5 w-3.5" />
        </Button>
        <Button
          onClick={onToggle}
          label={`Toggle ${project.name}`}
          className="grid w-6 self-stretch place-items-center"
        >
          <Ico
            name={collapsed ? "ChevronRight" : "ChevronDown"}
            className="h-3 w-3 text-ink-400"
          />
        </Button>
      </Div>

      {!!project.errorMsg && (
        <Button
          onClick={onOpenContainer}
          className="mb-1 flex min-h-9 max-md:min-h-11 w-full items-center gap-3 rounded-lg px-2.5 py-1.5 hover:bg-tint-strong"
        >
          <Ico name="AlertTriangle" className="h-4 w-4 text-accent-yellow" />
          <Span className="flex-1 text-[13px] font-medium text-ink-200">
            {project.status === "missing"
              ? "Workspace unavailable"
              : "Needs attention"}
          </Span>
          <Span className="text-xs font-medium text-ink-300 underline">
            Details
          </Span>
        </Button>
      )}

      {!collapsed && (
        <Div className="ml-[18px] border-l border-line-strong pl-1.5">
          <ScrollView
            nestedScrollEnabled
            keyboardShouldPersistTaps="handled"
            style={
              limit > CHATS_PER_PROJECT ? { maxHeight: 384 } : { flexGrow: 0 }
            }
          >
            {chats.length === 0 ? (
              <Button
                onClick={onNewChat}
                disabled={provisioning || !canCreateChat}
                className="flex min-h-8 items-center gap-1.5 rounded-lg pl-4 pr-2 text-[12.5px] text-ink-400 hover:bg-tint"
              >
                <Ico name="Plus" className="h-3.5 w-3.5" />
                <Span>New chat</Span>
              </Button>
            ) : (
              shown.map((chat) => (
                <ChatRow
                  key={chat.id}
                  nested
                  chat={chat}
                  active={chat.id === activeChatId}
                  actions={actions}
                />
              ))
            )}
          </ScrollView>
          {(remaining > 0 || limit > CHATS_PER_PROJECT) && (
            <Button
              onClick={() =>
                setLimit((current) =>
                  remaining > 0 ? current + CHATS_PAGE : CHATS_PER_PROJECT,
                )
              }
              className="flex min-h-8 w-full items-center rounded-lg pl-4 pr-2 text-sm text-ink-300 hover:bg-tint"
            >
              {remaining > 0 ? "Show more" : "Show less"}
            </Button>
          )}
        </Div>
      )}
    </Div>
  );
}
