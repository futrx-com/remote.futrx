import { useStreamingPresentation } from "@/modules/chat/hooks/web/useStreamingPresentation.web.ts";
import { useChatAttachment } from "@/modules/chat/hooks/web/useChatAttachment.web.ts";
import { useExtensionDrawerState } from "@/modules/chat/hooks/web/useExtensionDrawerState.web.ts";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import type { ConversationSearchHit } from "@/core/models/web/conversationSearch.web.ts";
import { ExtensionDrawer } from "@/modules/chat/ui/web/extensions/ExtensionDrawer.web.tsx";
import { ChatThread } from "@/modules/chat/ui/web/ChatThread.web.tsx";
import { MediaViewerOverlay } from "@/modules/chat/ui/web/files/MediaViewerOverlay.web.tsx";
import type { ChatComposerProps } from "@/modules/chat/ui/web/composer/ChatComposer.web.tsx";
import { WorkspaceActions } from "@/modules/chat/ui/web/header/WorkspaceActions.web.tsx";

import { useChat } from "@/modules/chat/hooks/useChat.ts";
import { useChatComposerController } from "@/modules/chat/hooks/web/useChatComposerController.web.ts";
import { useChatDrawerController } from "@/modules/chat/hooks/web/useChatDrawerController.web.ts";

import { useExtensionDrawers } from "@/modules/applications/hooks/web/useExtensionDrawers.web.ts";
import { useChatFind } from "@/modules/chat/hooks/web/useChatFind.web.ts";
import { useChatJumpRequest } from "@/modules/chat/hooks/web/useChatJumpRequest.web.ts";
import { useChatPreferences } from "@/modules/chat/hooks/web/useChatPreferences.web.ts";
import { useAgentCapabilities } from "@/modules/chat/hooks/web/useAgentCapabilities.web.ts";

import { useChatReadMarker } from "@/modules/chat/hooks/web/useChatReadMarker.web.ts";
import { useDismissShortcut } from "@/core/hooks/web/useDismissShortcut.web.ts";
import { useChatRunFinishedEvent } from "@/modules/chat/hooks/web/useChatRunFinishedEvent.web.ts";
import { SurfaceLauncher } from "@/modules/chat/ui/web/surfaces/SurfaceLauncher.web.tsx";

export function ChatContainer({
  chat,
  projects,
  onHamburger,
}: {
  chat: ChatMeta;
  projects: ProjectMeta[];
  onHamburger: () => void;
}) {
  const { streamingPresentationFor } = useStreamingPresentation();
  const { chatAttachmentService } = useChatAttachment();
  const { extensionDrawerState } = useExtensionDrawerState();

  const {
    meta,
    background,
    blocks,
    hydratedTextPart,
    eventCount,
    hasOlder,
    loadingOlder,
    status,
    locallyStartedTurn,
    handoff,
    error,
    canSendPrompt,
    sendPrompt,
    promptOutcome,
    cancel,
    stopActiveRun,
    respondInteraction,
    rewind,
    loadOlder,
    hasNewer,
    loadingNewer,
    showAround,
    loadNewer,
    returnToLatest,
    refreshMeta,
  } = useChat(chat.id);
  const preferences = useChatPreferences({
    chat,
    loadedMeta: meta,
    refreshMeta,
  });
  const { displayMeta, displayMode, selectedSkills, loadedSkills } =
    preferences;
  const agentCapabilities = useAgentCapabilities(displayMeta.projectId);
  const streamingPresentation = streamingPresentationFor(
    agentCapabilities.catalog,
    displayMeta.provider,
  );
  const attachmentBasePath = chatAttachmentService.basePath(
    displayMeta,
    projects,
  );
  const project = projects.find(
    (candidate) => candidate.id === displayMeta.projectId,
  );
  const composer = useChatComposerController({
    chatId: chat.id,
    eventCount,
    blockCount: blocks.length,
    status,
    canSendPrompt,
    sendPrompt,
    promptOutcome,
    rewind,
    stopActiveRun,
    refreshMeta,
    attachmentBasePath,
    projectId: displayMeta.projectId,
  });
  const drawers = useChatDrawerController({ chatId: chat.id });
  const extensionDrawerTarget = {
    chatId: chat.id,
    projectId: displayMeta.projectId,
    cwd: displayMeta.cwd,
  };
  const extensionDrawers = useExtensionDrawers(extensionDrawerTarget);
  // A drawer whose application was uninstalled while it was open is closed.
  const openExtensionDrawer = extensionDrawers.find(
    (drawer) => drawer.id === drawers.extensionDrawerId,
  );

  // `eventCount` stands in for "the thread changed": find re-reads the rendered
  // messages on it, so a match list cannot go stale against a streaming reply.
  // The event time find last jumped to; the message list keeps its block
  // rendered even when it is older than the visible window.
  const [revealT, setRevealT] = useState<number | null>(null);
  useEffect(() => setRevealT(null), [chat.id]);
  const { holdPosition } = composer.scroll;
  const revealHit = useCallback(
    async (hit: ConversationSearchHit) => {
      // Loading history grows the thread, which would otherwise pin it to the
      // bottom again before the jump scrolls.
      holdPosition();
      await showAround(hit.startSeq);
      setRevealT(hit.t);
    },
    [holdPosition, showAround],
  );
  // Newer messages grow the thread below the reader; keep their place.
  const loadNewerMessages = useCallback(async () => {
    holdPosition();
    await loadNewer();
  }, [holdPosition, loadNewer]);
  const jumpToLatest = useCallback(async () => {
    await returnToLatest();
    composer.scroll.jumpToBottom();
  }, [composer.scroll, returnToLatest]);
  const find = useChatFind({
    chatId: chat.id,
    scrollRef: composer.scroll.scrollRef,
    contentRef: composer.scroll.contentRef,
    revision: eventCount,
    revealHit,
  });

  // A message search in the sidebar can open this chat at a message. Act on
  // it once the latest history has loaded, so the jump is not overwritten.
  const { request: jumpRequest, take: takeJumpRequest } = useChatJumpRequest(
    chat.id,
  );
  const { openAt } = find;
  useEffect(() => {
    if (!jumpRequest || status === "loading") return;
    if (takeJumpRequest(jumpRequest))
      openAt(jumpRequest.query, jumpRequest.hit);
  }, [jumpRequest, takeJumpRequest, openAt, status]);

  useChatReadMarker({ chatId: chat.id, eventCount, status });
  // Escape cancels the reply being streamed, and is the weakest claim on the
  // key in a chat: it falls behind find-in-chat, a menu, and every modal, so
  // Escape only reaches the run when nothing is open over it.
  useDismissShortcut(cancel, {
    enabled: status === "streaming",
    fallback: true,
  });
  useChatRunFinishedEvent({
    chatId: chat.id,
    projectId: displayMeta.projectId,
    cwd: displayMeta.cwd,
    status,
  });
  const [launcherRequested, setLauncherRequested] = useState(false);
  const hasSurfaces = extensionDrawers.length > 0;
  const surfacesOpen = launcherRequested && hasSurfaces && !openExtensionDrawer;
  const docked = !!openExtensionDrawer;
  // The launcher gives way to whatever it, or a header button, opened.
  useEffect(() => {
    if (docked || !hasSurfaces) setLauncherRequested(false);
  }, [docked, hasSurfaces]);
  function closeDocked() {
    if (openExtensionDrawer) drawers.closeExtensionDrawer();
  }
  const surfaces = extensionDrawers.map((drawer) => ({
    id: `extension-${drawer.id}`,
    label: drawer.label,
    icon: (
      <span
        class="grid h-full w-full [&>svg]:h-full [&>svg]:w-full"
        dangerouslySetInnerHTML={{ __html: drawer.icon }}
      />
    ),
    onOpen: () => {
      setLauncherRequested(false);
      drawers.openExtensionDrawer(drawer.id);
    },
  }));
  const workspaceActions = {
    surfacesOpen,
    onToggleSurfaces: () => {
      if (!surfacesOpen) closeDocked();
      setLauncherRequested(!surfacesOpen);
    },
    cwd: displayMeta.cwd || "~",
    chatId: chat.id,
    projectId: displayMeta.projectId,
    extensionDrawers: extensionDrawers.map((drawer) => ({
      id: drawer.id,
      label: drawer.label,
      icon: drawer.icon,
      surfaceOnly: drawer.surfaceOnly,
      open: drawer === openExtensionDrawer,
      onToggle:
        drawer === openExtensionDrawer
          ? drawers.closeExtensionDrawer
          : () => drawers.openExtensionDrawer(drawer.id),
    })),
  };
  const activePane = openExtensionDrawer
    ? extensionDrawerState.paneName(openExtensionDrawer.id)
    : surfacesOpen
      ? "surfaces"
      : null;
  const previousMobilePane = useRef<typeof activePane>(null);

  useEffect(() => {
    if (!window.matchMedia("(max-width: 767px)").matches) return;

    if (activePane) {
      previousMobilePane.current = openExtensionDrawer?.surfaceOnly
        ? "surfaces"
        : activePane;
      requestAnimationFrame(() => {
        document
          .getElementById(`workspace-${activePane}-pane`)
          ?.querySelector<HTMLElement>("[data-workspace-pane-close]")
          ?.focus({ preventScroll: true });
      });
      return;
    }

    const closedPane = previousMobilePane.current;
    if (!closedPane) return;
    previousMobilePane.current = null;
    requestAnimationFrame(() => {
      const triggers = document.querySelectorAll<HTMLElement>(
        `[data-workspace-action="${closedPane}"]`,
      );
      Array.from(triggers)
        .find((trigger) => trigger.offsetParent !== null)
        ?.focus({ preventScroll: true });
    });
  }, [activePane]);

  const composerView: ChatComposerProps = {
    chatId: chat.id,
    background,
    projectId: displayMeta.projectId,
    streaming: status === "streaming",
    canSendPrompt,
    preferences: {
      provider: displayMeta.provider || "codex",
      accountId: displayMeta.accountId,
      model: displayMeta.model || "",
      mode: displayMode,
      reasoningEffort: displayMeta.reasoningEffort || "",
      serviceTier: displayMeta.serviceTier || "",
      approvalPolicy: displayMeta.approvalPolicy,
      sandboxPolicy: displayMeta.sandboxPolicy,
    },
    preferenceActions: {
      changeAgent: preferences.changeAgent,
      changeMode: preferences.changeMode,
      changeReasoningEffort: preferences.changeReasoningEffort,
      changeServiceTier: preferences.changeServiceTier,
      changeApprovalPolicy: preferences.changeApprovalPolicy,
      changeSandboxPolicy: preferences.changeSandboxPolicy,
    },
    queuedPrompts: composer.queue.queuedPrompts,
    selectedSkills,
    loadedSkills,
    attachments: composer.upload.attachments,
    uploading: composer.upload.uploading,
    dragging: composer.drag.dragging,
    text: composer.text,
    textareaRef: composer.textareaRef,
    fileInputRef: composer.fileInputRef,
    onTextChange: composer.setText,
    onFilesSelected: composer.upload.doUpload,
    onPaste: composer.handlePaste,
    onSend: composer.handleSend,
    onCancel: cancel,
    onRemoveQueued: composer.queue.removeQueuedPrompt,
    onRemoveAttachment: composer.upload.removeAttachment,
    onSelectSkill: preferences.selectSkill,
    onRemoveSelectedSkill: preferences.removeSelectedSkill,
  };

  return (
    <div class="relative flex-1 h-full min-h-0 overflow-hidden">
      <div
        class="flex h-full min-h-0 w-full overflow-hidden"
        data-extension-open={docked}
      >
        <div
          ref={composer.drag.dropRef}
          class="workspace-chat min-w-0 flex-1 h-full"
          data-pane-open={!!activePane}
        >
          <ChatThread
            find={find}
            chat={displayMeta}
            blocks={blocks}
            hydratedTextPart={hydratedTextPart}
            hasOlder={hasOlder}
            loadingOlder={loadingOlder}
            status={background.waiting ? "ready" : status}
            locallyStartedTurn={locallyStartedTurn}
            handoff={handoff}
            streamingPresentation={streamingPresentation}
            error={error}
            composer={composerView}
            showJump={composer.scroll.showJump || hasNewer}
            scrollRef={composer.scroll.scrollRef}
            contentRef={composer.scroll.contentRef}
            bottomRef={composer.scroll.bottomRef}
            onHamburger={onHamburger}
            onScroll={composer.scroll.onScroll}
            onJumpToBottom={() => void jumpToLatest()}
            onAnswerQuestion={composer.handleAnswerQuestion}
            onRespondInteraction={respondInteraction}
            onLoadOlder={loadOlder}
            hasNewer={hasNewer}
            loadingNewer={loadingNewer}
            onLoadNewer={loadNewerMessages}
            revealT={revealT}
            onRewind={composer.handleRewind}
            projectName={project?.name}
            projectStatus={project?.status}
            actions={
              <WorkspaceActions
                find={find}
                {...workspaceActions}
                orientation="horizontal"
              />
            }
            onToggleWork={composer.scroll.preservePositionOnToggle}
            onPickStarter={(prompt) => {
              composer.setText(prompt);
              requestAnimationFrame(() => {
                const textarea = composer.textareaRef.current;
                textarea?.focus();
                textarea?.setSelectionRange(prompt.length, prompt.length);
              });
            }}
          />
        </div>
        {hasSurfaces && (
          <SurfaceLauncher
            open={surfacesOpen}
            surfaces={surfaces}
            onClose={() => setLauncherRequested(false)}
          />
        )}
        {extensionDrawers.map((drawer) => (
          <ExtensionDrawer
            key={drawer.id}
            drawer={drawer}
            target={extensionDrawerTarget}
            projectSlug={project?.slug}
            open={drawer === openExtensionDrawer}
            onClose={drawers.closeExtensionDrawer}
          />
        ))}
      </div>
      <MediaViewerOverlay />
    </div>
  );
}
