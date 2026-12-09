import type { RefObject } from "preact";
import { useMemo, useRef, useState } from "preact/hooks";
import { modelShortLabel, providerDisplayLabel } from "../../../config/chat";
import type { QueuedPrompt, SelectedSkill } from "../../../models/chat";
import type { RegisteredSkill } from "../../../models/skill";
import type { Attachment } from "../../../models/upload";
import { commandPaletteState } from "../../../state/hooks/chat/commandPaletteState";
import { useComposerAgentCapabilities } from "../../../state/hooks/chat/useComposerAgentCapabilities";
import { useAuthContext } from "../../../state/context/AuthContext";
import { ChevronDown, Settings } from "../../primitives/icons";
import { AttachmentTray } from "./AttachmentTray";
import { AttachButton } from "./AttachButton";
import { CommandPalette, type CommandPaletteHandle } from "./CommandPalette";
import { ExtensionSlot } from "../../primitives/ExtensionSlot";
import { EXTENSION_SLOTS } from "../../../config/extensions";
import { ComposerAgentControls } from "./ComposerAgentControls";
import { ComposerDropOverlay } from "./ComposerDropOverlay";
import { ComposerExecutionControls } from "./ComposerExecutionControls";
import { PromptTextarea } from "./PromptTextarea";
import { QueuedPromptList } from "./QueuedPromptList";
import { SelectedSkillChips } from "./SelectedSkillChips";
import { SendControls } from "./SendControls";
import type { ComposerPreferenceActions, ComposerPreferences } from "./preferences";

export interface ChatComposerProps {
  projectId?: string;
  streaming: boolean;
  canSendPrompt: boolean;
  preferences: ComposerPreferences;
  preferenceActions: ComposerPreferenceActions;
  queuedPrompts: QueuedPrompt[];
  queuePaused?: boolean;
  queueFeedback?: string | null;
  queuePending?: boolean;
  canQueuePrompt?: boolean;
  onResumeQueue?: () => void;
  onRestoreQueuedDraft?: (id: string) => void;
  selectedSkills: SelectedSkill[];
  attachments: Attachment[];
  uploading: boolean;
  dragging: boolean;
  text: string;
  textareaRef: RefObject<HTMLTextAreaElement>;
  fileInputRef: RefObject<HTMLInputElement>;
  onTextChange: (text: string) => void;
  onFilesSelected: (files: File[]) => void;
  onPaste: (event: ClipboardEvent) => void;
  onSend: () => void;
  onCancel: () => void;
  onRemoveQueued: (id: string, localDraft: boolean) => void;
  onRemoveAttachment: (id: string) => void;
  onSelectSkill: (skill: RegisteredSkill) => void;
  onRemoveSelectedSkill: (skill: SelectedSkill) => void;
}

export function ChatComposer({
  projectId,
  streaming,
  canSendPrompt,
  preferences,
  preferenceActions,
  queuedPrompts,
  queuePaused,
  queueFeedback,
  queuePending,
  canQueuePrompt = streaming,
  onResumeQueue,
  onRestoreQueuedDraft,
  selectedSkills,
  attachments,
  uploading,
  dragging,
  text,
  textareaRef,
  fileInputRef,
  onTextChange,
  onFilesSelected,
  onPaste,
  onSend,
  onCancel,
  onRemoveQueued,
  onRemoveAttachment,
  onSelectSkill,
  onRemoveSelectedSkill,
}: ChatComposerProps) {
  const { agentAuth } = useAuthContext();
  const capabilityState = useComposerAgentCapabilities({
    projectId,
    provider: preferences.provider,
    model: preferences.model,
    mode: preferences.mode,
    reasoningEffort: preferences.reasoningEffort,
    serviceTier: preferences.serviceTier,
    actions: preferenceActions,
  });
  const {
    providerOptions,
    modelOptions,
    reasoningEffortOptions,
    serviceTierOptions,
    modeOptions,
    supportsExecutionPolicies,
    loading: modelsLoading,
    refreshing,
    error: capabilityError,
    refresh: refreshCapabilities,
  } = capabilityState;
  const [mobileSettingsOpen, setMobileSettingsOpen] = useState(false);
  const commandPaletteRef = useRef<CommandPaletteHandle | null>(null);
  const commandQueryText = useMemo(() => commandPaletteState.query(text), [text]);
  const showCommandPalette = commandQueryText !== null;
  const disconnected = !canSendPrompt && !canQueuePrompt;
  const hasContent = text.trim().length > 0 || attachments.some((attachment) => attachment.serverPath);
  const canSend = !uploading && !queuePending && !disconnected && hasContent;
  const providerLabel = providerOptions.find(
    (option) => option.value === preferences.provider,
  )?.label || providerDisplayLabel(preferences.provider);
  const modelLabel = modelOptions.find(
    (option) => option.value === preferences.model,
  )?.label || modelShortLabel(preferences.model);
  const providerAccounts = agentAuth.providers.find(
    (entry) => entry.provider === preferences.provider,
  )?.status.accounts;
  const effectiveAccountId = preferences.accountId || providerAccounts?.activeAccountId || "";
  const accountLabel = providerAccounts?.items.find(
    (account) => account.id === effectiveAccountId,
  )?.label;
  const settingsSummary = [providerLabel, accountLabel, modelLabel].filter(Boolean).join(" · ");
  const skillsEnabled = capabilityState.providerCapabilities?.features?.skills !== "none";
	const selectedModelCapability = capabilityState.providerCapabilities?.models.find(
		(item) => item.id === preferences.model,
	) ?? capabilityState.providerCapabilities?.models.find((item) => item.id === "");
	const attachmentsUnsupported = !!selectedModelCapability?.inputModalities?.length
		&& !selectedModelCapability.inputModalities.includes("image");
  const capabilityNotice = capabilityError
    || capabilityState.providerCapabilities?.warning
    || (capabilityState.providerCapabilities?.source === "fallback"
      ? "Using fallback capabilities; refresh to retry live discovery"
      : "");
  const hasExecutionControls =
    supportsExecutionPolicies
    || reasoningEffortOptions.length > 0
    || serviceTierOptions.length > 0
    || modeOptions.length > 1;

  function toggleMobileSettings() {
    setMobileSettingsOpen((open) => {
      if (!open) textareaRef.current?.blur();
      return !open;
    });
  }

  function handleCommandKeyDown(event: KeyboardEvent): boolean {
    if (!showCommandPalette) return false;
    return commandPaletteRef.current?.handleKeyDown(event) ?? false;
  }

  function dismissCommandPalette() {
    onTextChange("");
  }

  return (
    <div class="codex-composer-shell relative z-20 flex-none bg-canvas">
      {dragging && <ComposerDropOverlay />}

      {showCommandPalette && commandQueryText !== null && (
        <CommandPalette
          ref={commandPaletteRef}
          provider={preferences.provider}
          projectId={projectId}
          query={commandQueryText}
          onSelect={onSelectSkill}
          onDismiss={dismissCommandPalette}
        />
      )}

      <SelectedSkillChips skills={selectedSkills} onRemove={onRemoveSelectedSkill} />
      <QueuedPromptList queuedPrompts={queuedPrompts} onRemove={onRemoveQueued} paused={queuePaused} onResume={onResumeQueue} onRestore={onRestoreQueuedDraft} />
      {queuePending && <div class="px-3 pb-2 text-xs text-ink-400" role="status">Waiting for the server to confirm your queued prompt…</div>}
      {queueFeedback && <div class="px-3 pb-2 text-xs text-accent-red" role="alert">{queueFeedback}</div>}
      <AttachmentTray attachments={attachments} onRemove={onRemoveAttachment} />

      {/* One card: the prompt gets the full width, controls sit beneath it. */}
      <div class="codex-composer-card mx-3 mb-3 overflow-visible rounded-panel border border-line bg-surface shadow-pop">
        <form
          onSubmit={(event) => {
            event.preventDefault();
            onSend();
          }}
          class="codex-composer-form composer-form flex flex-col px-2.5 pt-2"
        >
          <PromptTextarea
            textareaRef={textareaRef}
            text={text}
            uploading={uploading}
            streaming={streaming}
            disconnected={disconnected}
            onTextChange={onTextChange}
            onPaste={onPaste}
            onSend={onSend}
            onKeyDown={handleCommandKeyDown}
          />

          <div class="codex-composer-control-deck flex min-w-0 items-center gap-1.5 pt-1.5">
            <AttachButton
              fileInputRef={fileInputRef}
              uploading={uploading}
              disconnected={disconnected}
              unsupported={attachmentsUnsupported}
              onFilesSelected={onFilesSelected}
            />

            {/* Outside the md-only wrapper below, so a contributed action is
                reachable on a phone too. */}
            <ExtensionSlot
              name={EXTENSION_SLOTS.composerActions}
              projectId={projectId}
            />

            <div class="hidden min-w-0 flex-1 items-center gap-1.5 md:flex">
              <ComposerAgentControls
                projectId={projectId}
                model={preferences.model}
                provider={preferences.provider}
                accountId={preferences.accountId}
                authProviders={agentAuth.providers}
                streaming={streaming}
                providerOptions={providerOptions}
                modelOptions={modelOptions}
                modelsLoading={modelsLoading}
                modelsRefreshing={refreshing}
                modelError={capabilityNotice}
                selectedSkills={selectedSkills}
                providerLabel={providerLabel}
                skillsEnabled={skillsEnabled}
                onSelectSkill={onSelectSkill}
                onAgentChange={preferenceActions.changeAgent}
                onRefreshModels={refreshCapabilities}
              />
              {hasExecutionControls && (
                <>
                  <span class="h-4 w-px flex-none bg-line-strong" aria-hidden="true" />
                  <ComposerExecutionControls
                    preferences={preferences}
                    preferenceActions={preferenceActions}
                    streaming={streaming}
                    reasoningEffortOptions={reasoningEffortOptions}
                    serviceTierOptions={serviceTierOptions}
                    modeOptions={modeOptions}
                    supportsExecutionPolicies={supportsExecutionPolicies}
                  />
                </>
              )}
            </div>

            <button
              type="button"
              onClick={toggleMobileSettings}
              class={`codex-mobile-settings-trigger flex h-8 min-w-0 flex-1 items-center gap-1.5 rounded-control px-2 text-left transition md:hidden
                      ${mobileSettingsOpen ? "bg-accent-blue/[0.14] text-accent-blue" : "text-ink-300 hover:bg-tint-strong"}`}
              aria-label={`${mobileSettingsOpen ? "Hide" : "Show"} composer settings. ${settingsSummary}`}
              aria-controls="mobile-composer-settings"
              aria-expanded={mobileSettingsOpen}
            >
              <Settings class="h-3.5 w-3.5 flex-none" aria-hidden="true" />
              <span class="min-w-0 flex-1 truncate text-[12px] font-medium">{settingsSummary}</span>
              <ChevronDown
                class={`h-3 w-3 flex-none transition-transform ${mobileSettingsOpen ? "rotate-180" : ""}`}
                aria-hidden="true"
              />
            </button>

            <SendControls
              streaming={streaming}
              canSend={canSend}
              disconnected={disconnected}
              onCancel={onCancel}
            />
          </div>
        </form>

        {mobileSettingsOpen && (
          <div
            id="mobile-composer-settings"
            class="codex-mobile-settings-panel border-t border-line px-2.5 pb-2.5 pt-2 md:hidden"
            role="group"
            aria-label="Composer settings"
          >
            <div class="mb-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-ink-400">
              Provider, account, and model
            </div>
            <ComposerAgentControls
              projectId={projectId}
              model={preferences.model}
              provider={preferences.provider}
              accountId={preferences.accountId}
              authProviders={agentAuth.providers}
              streaming={streaming}
              providerOptions={providerOptions}
              modelOptions={modelOptions}
              modelsLoading={modelsLoading}
              modelsRefreshing={refreshing}
              modelError={capabilityNotice}
              selectedSkills={selectedSkills}
              providerLabel={providerLabel}
              skillsEnabled={skillsEnabled}
              onSelectSkill={onSelectSkill}
              onAgentChange={preferenceActions.changeAgent}
              onRefreshModels={refreshCapabilities}
            />

            {hasExecutionControls && (
              <>
                <div class="mb-1.5 mt-2.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-ink-400">
                  Execution
                </div>
                <ComposerExecutionControls
                  preferences={preferences}
                  preferenceActions={preferenceActions}
                  streaming={streaming}
                  reasoningEffortOptions={reasoningEffortOptions}
                  serviceTierOptions={serviceTierOptions}
                  modeOptions={modeOptions}
                  supportsExecutionPolicies={supportsExecutionPolicies}
                />
              </>
            )}
          </div>
        )}
      </div>
    </div>
  );
}
