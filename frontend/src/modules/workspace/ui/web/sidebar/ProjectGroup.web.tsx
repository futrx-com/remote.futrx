import type { SyntheticEvent } from "react";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { useId, useState } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { DropPosition } from "@/modules/workspace/models/workspace.ts";
import {
  AlertTriangle,
  ChevronRight,
  Compose,
  Loader,
  Plus,
  Settings,
} from "@/core/ui/web/icons.web.tsx";
import { ProjectIcon } from "@/modules/projects/ui/web/ProjectIcon.web.tsx";
import { ProjectStatusDot } from "@/modules/projects/ui/web/ProjectStatusDot.web.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.web.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { ChatRow } from "@/modules/workspace/ui/web/sidebar/ChatRow.web.tsx";

const projectStatusLabel: Record<ProjectMeta["status"], string> = {
  running: "Running",
  stopped: "Stopped",
  provisioning: "Provisioning",
  error: "Container error",
  missing: "Container missing",
  "": "Status unknown",
};

const CHATS_PER_PROJECT = 5;
const CHATS_PAGE = 20;

const projectActionClass =
  "grid h-7 w-7 max-md:size-11 place-items-center rounded-lg text-ink-400 transition-colors " +
  "hover:bg-tint-strong hover:text-ink-50";

export function ProjectGroup({
  project,
  chats,
  activeChatId,
  collapsed,
  onToggle,
  onNewChat,
  onOpenContainer,
  onSelectChat,
  onDeleteChat,
  onToggleChatUnread,
  onForkChat,
  onRenameChat,
  draggable,
  dragging,
  dropPosition,
  onDragStart,
  onDragOver,
  onDragLeave,
  onDrop,
  onDragEnd,
}: {
  project: ProjectMeta;
  chats: ChatMeta[];
  activeChatId: string | null;
  collapsed: boolean;
  onToggle: () => void;
  onNewChat: () => void;
  onOpenContainer: (tab?: "general") => void;
  onSelectChat: (chatId: string) => void;
  onDeleteChat: (chat: ChatMeta, event: SyntheticEvent) => void;
  onToggleChatUnread: (chat: ChatMeta, event: SyntheticEvent) => void;
  onForkChat: (chat: ChatMeta, event: SyntheticEvent) => void;
  onRenameChat: (chat: ChatMeta, title: string) => void;
  draggable?: boolean;
  dragging?: boolean;
  dropPosition?: DropPosition | null;
  onDragStart?: (event: DragEvent) => void;
  onDragOver?: (event: DragEvent) => void;
  onDragLeave?: (event: DragEvent) => void;
  onDrop?: (event: DragEvent) => void;
  onDragEnd?: (event: DragEvent) => void;
}) {
  const statusId = useId();
  const canCreateChat =
    useEffectivePermissions(project.id)["chats.project.create"] === true;
  const provisioning = project.status === "provisioning";
  // Chats that are working or waiting to be read are never folded out of sight.
  const needsAttention = (chat: ChatMeta) =>
    chat.running ||
    (chat.id !== activeChatId &&
      (chat.lastMessageAt || 0) > (chat.lastReadAt || 0));
  const hasActivity = chats.some(needsAttention);
  // Keep the open chat in the list even when it falls beyond the current page.
  const [limit, setLimit] = useState(CHATS_PER_PROJECT);
  const shown = chats.filter(
    (chat, index) =>
      index < limit || chat.id === activeChatId || needsAttention(chat),
  );
  const remaining = chats.length - shown.length;

  return (
    <div
      className={`sidebar-project relative min-h-0 ${dragging ? "opacity-40" : ""}`}
      onDragOver={onDragOver as any}
      onDragLeave={onDragLeave as any}
      onDrop={onDrop as any}
    >
      {/* A line in the gap, not a tint on the whole group: it says where the
          project lands, which a block highlight cannot express. */}
      {dropPosition && (
        <div
          aria-hidden="true"
          className={`pointer-events-none absolute inset-x-1 z-10 h-0.5 rounded-full bg-accent-blue
                  ${dropPosition === "before" ? "-top-px" : "-bottom-px"}`}
        />
      )}

      <div
        className={`group/head sidebar-project-header sidebar-row relative min-h-9 pe-6 ${draggable ? "cursor-grab active:cursor-grabbing" : ""}`}
        draggable={draggable}
        onDragStart={onDragStart as any}
        onDragEnd={onDragEnd as any}
      >
        <button
          type="button"
          onClick={onToggle}
          className="flex min-w-0 flex-1 items-center gap-3 self-stretch rounded-lg px-2.5 py-1 text-left"
          aria-expanded={!collapsed}
          aria-describedby={statusId}
          aria-label={
            collapsed ? `Expand ${project.name}` : `Collapse ${project.name}`
          }
        >
          <ProjectIcon />
          <span
            dir="auto"
            className="min-w-0 flex-1 truncate text-sm font-semibold text-ink-100"
            title={project.name}
          >
            {project.name}
          </span>
          <span id={statusId} className="sr-only">
            {projectStatusLabel[project.status]}
          </span>
          {(provisioning ||
            (!project.errorMsg &&
              (project.status === "error" ||
                project.status === "missing"))) && (
            <ProjectStatusDot status={project.status} />
          )}
          {hasActivity && collapsed && (
            <span
              className="h-1.5 w-1.5 flex-none rounded-full bg-accent-blue"
              title="Running or unread chats"
            />
          )}
          <span
            className="absolute inset-y-0 end-0 grid w-6 place-items-center"
            aria-hidden="true"
          >
            <ChevronRight
              className={`h-3 w-3 text-ink-400 ${collapsed ? "rtl:rotate-180" : "rotate-90"}`}
            />
          </span>
        </button>

        {/* Project-level actions stay out of the way until the header is touched. */}
        <div className="flex flex-none items-center md:opacity-0 md:group-hover/head:opacity-100 md:group-focus-within/head:opacity-100">
          <ExtensionSlot
            name={EXTENSION_SLOTS.projectRowActions}
            projectId={project.id}
            projectName={project.name}
          />
          <button
            type="button"
            onClick={(event) => {
              event.stopPropagation();
              onOpenContainer();
            }}
            className={projectActionClass}
            aria-label={`Open container info for ${project.name}`}
            title="Container info"
          >
            <Settings className="h-3.5 w-3.5" />
          </button>
          <button
            type="button"
            onClick={(event) => {
              event.stopPropagation();
              onNewChat();
            }}
            disabled={provisioning || !canCreateChat}
            className={`${projectActionClass} disabled:cursor-not-allowed disabled:opacity-40`}
            aria-label="New chat in project"
            title={
              provisioning
                ? "Project is still provisioning"
                : "New chat in this project"
            }
          >
            <Compose className="h-3.5 w-3.5" />
          </button>
        </div>
      </div>

      {project.errorMsg && (
        <ProjectErrorNotice
          project={project}
          onOpen={() => onOpenContainer("general")}
        />
      )}

      {!collapsed && (
        <div className="project-chats">
          <div
            className={
              limit > CHATS_PER_PROJECT
                ? "max-h-[min(40dvh,24rem)] overflow-y-auto touch-scroll scrollbar-thin"
                : undefined
            }
          >
            {chats.length === 0 ? (
              <button
                type="button"
                onClick={onNewChat}
                disabled={provisioning || !canCreateChat}
                className="inline-flex min-h-8 items-center gap-1.5 rounded-lg ps-4 pe-2
                       text-[12.5px] text-ink-400 transition-colors hover:bg-tint hover:text-ink-100
                       disabled:cursor-not-allowed disabled:opacity-40"
              >
                <Plus className="h-3.5 w-3.5" /> New chat
              </button>
            ) : (
              shown.map((chat) => (
                <ChatRow
                  key={chat.id}
                  chat={chat}
                  active={chat.id === activeChatId}
                  onSelect={() => onSelectChat(chat.id)}
                  onDelete={(event) => onDeleteChat(chat, event)}
                  onToggleUnread={(event) => onToggleChatUnread(chat, event)}
                  onFork={(event) => onForkChat(chat, event)}
                  onRename={(title) => onRenameChat(chat, title)}
                />
              ))
            )}
          </div>
          {(remaining > 0 || limit > CHATS_PER_PROJECT) && (
            <button
              type="button"
              onClick={() =>
                setLimit((current) =>
                  remaining > 0 ? current + CHATS_PAGE : CHATS_PER_PROJECT,
                )
              }
              className="min-h-8 w-full rounded-lg ps-4 pe-2 text-start text-sm text-ink-300 transition-colors hover:bg-tint hover:text-ink-100"
            >
              {remaining > 0 ? "Show more" : "Show less"}
            </button>
          )}
        </div>
      )}
    </div>
  );
}

function projectErrorSummary(project: ProjectMeta) {
  if (project.setupRepair?.state === "running") return "Repairing setup…";
  if (project.setupRepair?.state === "failed") return "Setup repair failed";
  const error = project.errorMsg?.trim() ?? "";
  if (project.setupFailed || error.startsWith("run /workspace/setup.sh:")) {
    if (/^run \/workspace\/setup\.sh: context cancel(?:l)?ed\b/i.test(error))
      return "Setup interrupted";
    if (
      /^run \/workspace\/setup\.sh: (?:context deadline exceeded|exit status 124)\b/i.test(
        error,
      )
    )
      return "Setup timed out";
    return "Project setup failed";
  }
  if (project.status === "missing") return "Workspace unavailable";
  return "Needs attention";
}

function ProjectErrorNotice({
  project,
  onOpen,
}: {
  project: ProjectMeta;
  onOpen: () => void;
}) {
  const repairing = project.setupRepair?.state === "running";
  const summary = projectErrorSummary(project);
  return (
    <button
      type="button"
      onClick={onOpen}
      aria-label={`${project.name} — ${summary}. View details`}
      className="group/notice mb-1 flex min-h-9 w-full items-center gap-3 rounded-lg px-2.5 py-1.5 text-start transition-colors hover:bg-tint-strong focus-visible:bg-tint-strong max-md:min-h-11"
    >
      <span
        className="grid size-[18px] flex-none place-items-center"
        aria-hidden="true"
      >
        {repairing ? (
          <Loader className="size-4 text-accent-blue motion-safe:animate-spin" />
        ) : (
          <AlertTriangle className="size-4 text-accent-yellow" />
        )}
      </span>
      <span className="min-w-0 flex-1 text-[13px] font-medium leading-5 text-ink-200">
        {summary}
      </span>
      <span className="flex-none text-xs font-medium text-ink-300 underline decoration-ink-400/50 underline-offset-[3px] group-hover/notice:text-ink-50">
        Details
      </span>
    </button>
  );
}
