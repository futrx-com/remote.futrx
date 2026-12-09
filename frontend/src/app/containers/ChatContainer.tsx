import type { ChatMeta } from "../../models/chat";
import type { ProjectMeta } from "../../models/project";
import { useCallback, useEffect, useRef, useState } from "preact/hooks";
import type { ConversationSearchHit } from "../../api/chat/chatTranscriptApi";
import { BrowserDrawer } from "../../ui/chat/browser/BrowserDrawer";
import { ExtensionDrawer } from "../../ui/chat/extensions/ExtensionDrawer";
import { ChatThread } from "../../ui/chat/ChatThread";
import { MediaViewerOverlay } from "../../ui/chat/files/MediaViewerOverlay";
import type { ChatComposerProps } from "../../ui/chat/composer/ChatComposer";
import { WorkspaceActions } from "../../ui/chat/header/WorkspaceActions";
import { HistoryDrawer } from "../../ui/chat/history/HistoryDrawer";
import { chatAttachmentService } from "../../services/chat/chatAttachmentService.ts";
import { useChat } from "../../state/hooks/chat/useChat";
import { useChatBrowserController } from "../../state/hooks/chat/useChatBrowserController";
import { useChatComposerController } from "../../state/hooks/chat/useChatComposerController";
import { useChatDrawerController } from "../../state/hooks/chat/useChatDrawerController";
import { extensionDrawerState } from "../../state/hooks/chat/extensionDrawerState";
import { useExtensionDrawers } from "../../state/hooks/extensions/useExtensionDrawers";
import { useChatFind } from "../../state/hooks/chat/useChatFind";
import { useChatJumpRequest } from "../../state/hooks/chat/useChatJumpRequest";
import { chatJumpRequestService } from "../../services/chat/chatJumpRequestService.ts";
import { useChatPreferences } from "../../state/hooks/chat/useChatPreferences";
import { useAgentCapabilities } from "../../state/hooks/chat/useAgentCapabilities";
import { streamingPresentationFor } from "../../services/chat/streamingPresentation";
import { useChatReadMarker } from "../../state/hooks/chat/useChatReadMarker";
import { useDismissShortcut } from "../../state/hooks/shared/useDismissShortcut.ts";
import { useWorkspaceGitRepos } from "../../state/hooks/chat/useWorkspaceGitRepos";
import { useEffectivePermissions } from "../../state/hooks/permissions/useEffectivePermissions";
import { SurfaceLauncher } from "../../ui/chat/surfaces/SurfaceLauncher";
import { Clock, Monitor } from "../../ui/primitives/icons";

export function ChatContainer({
  chat,
  projects,
  onHamburger,
}: {
  chat: ChatMeta;
  projects: ProjectMeta[];
  onHamburger: () => void;
}) {
  const {
    meta,
    blocks,
    hydratedTextPart,
    eventCount,
    hasOlder,
    loadingOlder,
    status,
    locallyStartedTurn,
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
  const preferences = useChatPreferences({ chat, loadedMeta: meta, refreshMeta });
  const { displayMeta, displayMode, selectedSkills } = preferences;
  const agentCapabilities = useAgentCapabilities(displayMeta.projectId);
  const streamingPresentation = streamingPresentationFor(agentCapabilities.catalog, displayMeta.provider);
  const attachmentBasePath = chatAttachmentService.basePath(displayMeta, projects);
  const project = projects.find((candidate) => candidate.id === displayMeta.projectId);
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
  const browser = useChatBrowserController({
    chat: displayMeta,
    projects,
    blocks,
    text: composer.text,
    setText: composer.setText,
    textareaRef: composer.textareaRef,
  });
  const drawers = useChatDrawerController({
    chatId: chat.id,
    showBrowser: browser.openBrowserDrawer,
    hideBrowser: browser.closeBrowserDrawer,
  });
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
  const revealHit = useCallback(async (hit: ConversationSearchHit) => {
    // Loading history grows the thread, which would otherwise pin it to the
    // bottom again before the jump scrolls.
    holdPosition();
    await showAround(hit.startSeq);
    setRevealT(hit.t);
  }, [holdPosition, showAround]);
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
  const jumpRequest = useChatJumpRequest(chat.id);
  const { openAt } = find;
  useEffect(() => {
    if (!jumpRequest || status === "loading") return;
    if (chatJumpRequestService.take(jumpRequest)) openAt(jumpRequest.query, jumpRequest.hit);
  }, [jumpRequest, openAt, status]);

  useChatReadMarker({ chatId: chat.id, eventCount, status });
  // Escape cancels the reply being streamed, and is the weakest claim on the
  // key in a chat: it falls behind find-in-chat, a menu, and every modal, so
  // Escape only reaches the run when nothing is open over it.
  useDismissShortcut(cancel, { enabled: status === "streaming", fallback: true });
  const { hasRepos } = useWorkspaceGitRepos({ chatId: chat.id, status });
  const [surfacesOpen, setSurfacesOpen] = useState(false);
  const docked = drawers.historyOpen || !!openExtensionDrawer || browser.browserOpen;
  // The launcher gives way to whatever it, or a header button, opened.
  useEffect(() => { if (docked) setSurfacesOpen(false); }, [docked]);
  function closeDocked() {
    if (drawers.historyOpen) drawers.closeHistory();
    if (openExtensionDrawer) drawers.closeExtensionDrawer();
    if (browser.browserOpen) browser.closeBrowserDrawer();
  }
  const permissions = useEffectivePermissions(displayMeta.projectId);
  const permissionPrefix = displayMeta.projectId ? "workspace." : "workspace.host";
  const surfaces = [
    ...(permissions[permissionPrefix + "browser.use"] ? [{
      id: "browser",
      label: "Browser",
      icon: <Monitor class="h-full w-full" />,
      onOpen: () => { setSurfacesOpen(false); drawers.openBrowser(); },
    }] : []),
    ...extensionDrawers.map((drawer) => ({
      id: `extension-${drawer.id}`,
      label: drawer.label,
      icon: <span class="grid h-full w-full [&>svg]:h-full [&>svg]:w-full" dangerouslySetInnerHTML={{ __html: drawer.icon }} />,
      onOpen: () => { setSurfacesOpen(false); drawers.openExtensionDrawer(drawer.id); },
    })),
    ...(hasRepos && permissions[permissionPrefix + "git.use"] ? [{
      id: "history",
      label: "Git history",
      icon: <Clock class="h-full w-full" />,
      onOpen: () => { setSurfacesOpen(false); drawers.openHistory(); },
    }] : []),
  ];
  const workspaceActions = {
    surfacesOpen,
    onToggleSurfaces: () => {
      if (!surfacesOpen) closeDocked();
      setSurfacesOpen(!surfacesOpen);
    },
    cwd: displayMeta.cwd || "~",
    chatId: chat.id,
    projectId: displayMeta.projectId,
    extensionDrawers: extensionDrawers.map((drawer) => ({
      id: drawer.id,
      label: drawer.label,
      icon: drawer.icon,
      open: drawer === openExtensionDrawer,
      onToggle: drawer === openExtensionDrawer
        ? drawers.closeExtensionDrawer
        : () => drawers.openExtensionDrawer(drawer.id),
    })),
    onToggleBrowser: browser.browserOpen ? browser.closeBrowserDrawer : drawers.openBrowser,
    onToggleHistory: drawers.historyOpen ? drawers.closeHistory : drawers.openHistory,
    browserOpen: browser.browserOpen,
    historyOpen: drawers.historyOpen,
    showHistory: hasRepos,
  };
  const activePane = drawers.historyOpen
    ? "history"
    : openExtensionDrawer
      ? extensionDrawerState.paneName(openExtensionDrawer.id)
      : browser.browserOpen
        ? "browser"
        : surfacesOpen
          ? "surfaces"
          : null;
  const previousMobilePane = useRef<typeof activePane>(null);

  useEffect(() => {
    if (!window.matchMedia("(max-width: 767px)").matches) return;

    if (activePane) {
      previousMobilePane.current = activePane;
      requestAnimationFrame(() => {
        document
          .getElementById(`workspace-${activePane}-pane`)
          ?.querySelector<HTMLElement>("[data-workspace-pane-close]")
          ?.focus();
      });
      return;
    }

    const closedPane = previousMobilePane.current;
    if (!closedPane) return;
    previousMobilePane.current = null;
    requestAnimationFrame(() => {
      const triggers = document.querySelectorAll<HTMLElement>(
        `[data-workspace-action="${closedPane}"]`
      );
      Array.from(triggers).find((trigger) => trigger.offsetParent !== null)?.focus();
    });
  }, [activePane]);

  const composerView: ChatComposerProps = {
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
      <div class="flex h-full min-h-0 w-full overflow-hidden">
        <div class={`min-w-0 flex-1 h-full ${activePane ? "hidden md:block" : ""}`}>
          <ChatThread
            find={find}
            chat={displayMeta}
            blocks={blocks}
            hydratedTextPart={hydratedTextPart}
            hasOlder={hasOlder}
            loadingOlder={loadingOlder}
            status={status}
            locallyStartedTurn={locallyStartedTurn}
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
            actions={<WorkspaceActions {...workspaceActions} orientation="horizontal" />}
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
        {surfacesOpen && !docked && (
          <SurfaceLauncher surfaces={surfaces} onClose={() => setSurfacesOpen(false)} />
        )}
        <HistoryDrawer
          chatId={chat.id}
          open={drawers.historyOpen}
          onClose={drawers.closeHistory}
        />
        <BrowserDrawer
          open={browser.browserOpen}
          projectId={browser.browserProject?.id || ""}
          projectName={browser.browserProject?.name || ""}
          projectSlug={browser.browserProject?.slug || ""}
          apps={browser.containerApps}
          appsLoading={browser.appsLoading}
          selectedPort={browser.selectedAppPort}
          onSelectPort={browser.setSelectedAppPort}
          onRefreshApps={() => void browser.loadContainerApps()}
          onCaptureElement={browser.insertBrowserElementContext}
          onClose={browser.closeBrowserDrawer}
        />
        {extensionDrawers.map((drawer) => (
          <ExtensionDrawer
            key={drawer.id}
            drawer={drawer}
            target={extensionDrawerTarget}
            open={drawer === openExtensionDrawer}
            onClose={drawers.closeExtensionDrawer}
          />
        ))}
      </div>
      <MediaViewerOverlay />
    </div>
  );
}
