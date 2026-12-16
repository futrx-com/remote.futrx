import { ShortcutButton } from "./ShortcutButton.web.tsx";
import type { ChatFind } from "@/modules/chat/hooks/web/useChatFind.web.ts";
import { useExtensionDrawerState } from "@/modules/chat/hooks/web/useExtensionDrawerState.web.ts";
import { useWorkspaceActionTooltip } from "@/core/hooks/web/useWorkspaceActionTooltip.web.ts";
import type { ComponentChildren } from "preact";
import { useId, useState } from "preact/hooks";
import { useDismissKeyDown } from "@/core/hooks/web/useDismissKeyDown.web.ts";
import { PanelRight } from "@/core/ui/web/icons.web.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.web.tsx";

import { EXTENSION_SLOTS } from "@/modules/applications/constants/web/extensions.web.ts";
import { DEFAULT_WORKSPACE_PATH } from "@/modules/workspace/constants/workspace.ts";

// Two states only, and they never fight over the same property: Tailwind emits
// utilities in file order, so an "expanded" colour appended after a base colour
// would silently lose. Pick one complete class string instead.
const actionBase =
  "workspace-action relative inline-flex h-8 w-8 flex-none items-center justify-center " +
  "rounded-control transition-colors";
const actionIdle = `${actionBase} text-ink-400 hover:bg-tint-strong hover:text-ink-50`;
const actionIcon = "h-4 w-4 flex-none";

/** One drawer an installed application docks beside the chat. */
export interface ExtensionDrawerAction {
  id: string;
  label: string;
  /** Inline SVG supplied by the application. */
  icon: string;
  surfaceOnly?: boolean;
  open: boolean;
  onToggle: () => void;
}

const actionExpanded = `${actionBase} bg-accent-blue/[0.14] text-accent-blue hover:bg-accent-blue/20`;

export function WorkspaceActions({
  find,
  cwd,
  chatId,
  projectId,
  extensionDrawers,
  surfacesOpen,
  onToggleSurfaces,
  orientation,
}: {
  find: Pick<ChatFind, "open" | "show" | "close">;
  cwd: string;
  chatId?: string;
  projectId?: string;
  extensionDrawers: ExtensionDrawerAction[];
  surfacesOpen: boolean;
  onToggleSurfaces: () => void;
  orientation: "horizontal" | "vertical";
}) {
  const { extensionDrawerState } = useExtensionDrawerState();

  const workspacePath = cwd && cwd !== "~" ? cwd : DEFAULT_WORKSPACE_PATH;
  const tooltipPlacement = orientation === "horizontal" ? "below" : "left";

  return (
    <div
      class={`flex items-center gap-0.5 ${orientation === "horizontal" ? "flex-row" : "flex-col"}`}
    >
      <ExtensionSlot
        name={EXTENSION_SLOTS.chatHeaderActions}
        chatId={chatId}
        projectId={projectId}
        cwd={workspacePath}
        tooltipPlacement={tooltipPlacement}
      />
      {extensionDrawers
        .filter((drawer) => !drawer.surfaceOnly)
        .map((drawer) => (
          <WorkspaceAction
            key={drawer.id}
            icon={
              <span
                aria-hidden="true"
                class={`grid place-items-center ${actionIcon} [&>svg]:h-full [&>svg]:w-full`}
                dangerouslySetInnerHTML={{ __html: drawer.icon }}
              />
            }
            onClick={drawer.onToggle}
            label={drawer.open ? `Close ${drawer.label}` : drawer.label}
            tooltip={
              drawer.open ? `Close ${drawer.label}` : `Open ${drawer.label}`
            }
            expanded={drawer.open}
            controls={extensionDrawerState.paneElementId(drawer.id)}
            action={extensionDrawerState.paneName(drawer.id)}
            tooltipPlacement={tooltipPlacement}
          />
        ))}
      <span
        class="mx-1 h-4 w-px bg-line-strong first:hidden"
        aria-hidden="true"
      />
      <ShortcutButton find={find} />
      {extensionDrawers.length > 0 && (
        <WorkspaceAction
          icon={
            <PanelRight
              aria-hidden="true"
              focusable="false"
              class={actionIcon}
            />
          }
          onClick={onToggleSurfaces}
          label={surfacesOpen ? "Close surfaces" : "Open a surface"}
          tooltip={surfacesOpen ? "Close surfaces" : "Open a surface"}
          expanded={surfacesOpen}
          controls="workspace-surfaces-pane"
          action="surfaces"
          tooltipPlacement={tooltipPlacement}
        />
      )}
    </div>
  );
}

function WorkspaceAction({
  icon,
  label,
  tooltip,
  onClick,
  expanded,
  controls,
  action,
  tooltipPlacement,
}: {
  icon: ComponentChildren;
  label: string;
  tooltip: string;
  onClick?: () => void;
  expanded?: boolean;
  controls?: string;
  action?: string;
  tooltipPlacement: "below" | "left";
}) {
  const { workspaceActionTooltipClass } = useWorkspaceActionTooltip();

  const tooltipId = useId();
  const [isHovered, setIsHovered] = useState(false);
  const [isFocused, setIsFocused] = useState(false);
  const [isDismissed, setIsDismissed] = useState(false);
  const onKeyDown = useDismissKeyDown((event) => {
    setIsDismissed(true);
    event.stopPropagation();
  });
  const isTooltipOpen = !isDismissed && (isHovered || isFocused);
  const interactionProps = {
    "aria-describedby": tooltipId,
    "aria-label": label,
    onBlur: () => {
      setIsFocused(false);
      setIsDismissed(false);
    },
    onFocus: () => {
      setIsFocused(true);
      setIsDismissed(false);
    },
    onKeyDown,
    onMouseEnter: () => {
      setIsHovered(true);
      setIsDismissed(false);
    },
    onMouseLeave: () => setIsHovered(false),
  };
  const content = (
    <>
      {icon}
      <span
        id={tooltipId}
        role="tooltip"
        class={workspaceActionTooltipClass(tooltipPlacement, isTooltipOpen)}
      >
        {tooltip}
      </span>
    </>
  );

  return (
    <button
      {...interactionProps}
      type="button"
      onClick={onClick}
      aria-expanded={expanded}
      aria-controls={controls}
      data-workspace-action={action}
      class={expanded ? actionExpanded : actionIdle}
    >
      {content}
    </button>
  );
}
