import type {
  KeyboardEvent as ReactKeyboardEvent,
  ClipboardEvent as ReactClipboardEvent,
} from "react";
import { BackgroundTasks } from "@/modules/chat/ui/web/composer/BackgroundTasks.web.tsx";
import type { BackgroundActivity } from "@/modules/chat/models/backgroundTask.ts";
import { type RefObject } from "react";
import { useMemo, useRef, useState } from "react";
import {
  modelShortLabel,
  providerDisplayLabel,
} from "@/modules/chat/constants/chat.ts";
import type {
  QueuedPrompt,
  SelectedSkill,
} from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import type { Attachment } from "@/modules/chat/models/upload.ts";
import { useCommandQuery } from "@/modules/chat/hooks/useCommandPalette.ts";
import { useComposerAgentCapabilities } from "@/modules/chat/hooks/useComposerAgentCapabilities.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useIsNarrow } from "@/core/hooks/web/useIsNarrow.web.ts";
import { COMPOSER_NARROW_WIDTH } from "@/core/constants/web/viewport.web.ts";
import { ChevronDown } from "@/core/ui/web/icons.web.tsx";
import { ProviderIcon } from "@/core/ui/web/ProviderIcon.web.tsx";
import { AttachmentTray } from "@/modules/chat/ui/web/composer/AttachmentTray.web.tsx";
import { AttachButton } from "@/modules/chat/ui/web/composer/AttachButton.web.tsx";
import {
  CommandPalette,
  type CommandPaletteHandle,
} from "@/modules/chat/ui/web/composer/CommandPalette.web.tsx";
import { ExtensionSlot } from "@/modules/applications/ui/web/ExtensionSlot.web.tsx";
import { EXTENSION_SLOTS } from "@/modules/applications/constants/extensions.ts";
import { ComposerAgentControls } from "@/modules/chat/ui/web/composer/ComposerAgentControls.web.tsx";
import { ComposerDropOverlay } from "@/modules/chat/ui/web/composer/ComposerDropOverlay.web.tsx";
import { ComposerExecutionControls } from "@/modules/chat/ui/web/composer/ComposerExecutionControls.web.tsx";
import { PromptTextarea } from "@/modules/chat/ui/web/composer/PromptTextarea.web.tsx";
import { QueuedPromptList } from "@/modules/chat/ui/web/composer/QueuedPromptList.web.tsx";
import { SelectedSkillChips } from "@/modules/chat/ui/web/composer/SelectedSkillChips.web.tsx";
import { SendControls } from "@/modules/chat/ui/web/composer/SendControls.web.tsx";
import type {
  ComposerPreferenceActions,
  ComposerPreferences,
} from "@/modules/chat/models/composerPreferences.ts";

export interface ChatComposerProps {
  chatId?: string;
  background?: BackgroundActivity;
  projectId?: string;
  streaming: boolean;
  canSendPrompt: boolean;
  preferences: ComposerPreferences;
  preferenceActions: ComposerPreferenceActions;
  queuedPrompts: QueuedPrompt[];
  selectedSkills: SelectedSkill[];
  loadedSkills: SelectedSkill[];
  attachments: Attachment[];
  uploading: boolean;
  dragging: boolean;
  text: string;
  textareaRef: RefObject<HTMLTextAreaElement | null>;
  fileInputRef: RefObject<HTMLInputElement | null>;
  onTextChange: (text: string) => void;
  onFilesSelected: (files: File[]) => void;
  onPaste: (event: ReactClipboardEvent) => void;
  onSend: () => void;
  onCancel: () => void;
  onRemoveQueued: (id: string) => void;
  onRemoveAttachment: (id: string) => void;
  onSelectSkill: (skill: RegisteredSkill) => void;
  onRemoveSelectedSkill: (skill: SelectedSkill) => void;
}

export function ChatComposer({
  chatId,
  background,
  projectId,
  streaming,
  canSendPrompt,
  preferences,
  preferenceActions,
  queuedPrompts,
  selectedSkills,
  loadedSkills,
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
  const cardRef = useRef<HTMLDivElement>(null);
  const narrow = useIsNarrow(cardRef, COMPOSER_NARROW_WIDTH);
  const commandPaletteRef = useRef<CommandPaletteHandle | null>(null);
  const command = useCommandQuery(
    text,
    textareaRef,
    onTextChange,
    onSelectSkill,
  );
  const disconnected = !canSendPrompt && !streaming;
  const hasContent =
    text.trim().length > 0 ||
    attachments.some((attachment) => attachment.serverPath);
  const canSend = !uploading && !disconnected && hasContent;
  const providerLabel =
    providerOptions.find((option) => option.value === preferences.provider)
      ?.label || providerDisplayLabel(preferences.provider);
  const modelLabel =
    modelOptions.find((option) => option.value === preferences.model)?.label ||
    modelShortLabel(preferences.model);
  const providerAccounts = agentAuth.providers.find(
    (entry) => entry.provider === preferences.provider,
  )?.status.accounts;
  const effectiveAccountId =
    preferences.accountId || providerAccounts?.activeAccountId || "";
  const accountLabel = providerAccounts?.items.find(
    (account) => account.id === effectiveAccountId,
  )?.label;
  const settingsSummary = [providerLabel, accountLabel, modelLabel]
    .filter(Boolean)
    .join(" · ");
  const skillsEnabled =
    capabilityState.providerCapabilities?.features?.skills !== "none";
  const selectedModelCapability =
    capabilityState.providerCapabilities?.models.find(
      (item) => item.id === preferences.model,
    ) ??
    capabilityState.providerCapabilities?.models.find((item) => item.id === "");
  const attachmentsUnsupported =
    !!selectedModelCapability?.inputModalities?.length &&
    !selectedModelCapability.inputModalities.includes("image");
  const capabilityNotice =
    capabilityError ||
    capabilityState.providerCapabilities?.warning ||
    (capabilityState.providerCapabilities?.source === "fallback"
      ? "Using fallback capabilities; refresh to retry live discovery"
      : "");
  const hasExecutionControls =
    supportsExecutionPolicies ||
    reasoningEffortOptions.length > 0 ||
    serviceTierOptions.length > 0 ||
    modeOptions.length > 1;

  function toggleMobileSettings() {
    setMobileSettingsOpen((open) => {
      if (!open) textareaRef.current?.blur();
      return !open;
    });
  }

  function handleCommandKeyDown(event: ReactKeyboardEvent): boolean {
    if (command.query === null) return false;
    if (["ArrowLeft", "ArrowRight", "Home", "End"].includes(event.key)) {
      command.dismiss();
      return false;
    }
    return commandPaletteRef.current?.handleKeyDown(event) ?? false;
  }

  return (
    <div className="codex-composer-shell relative z-20 flex-none bg-canvas">
      <div className="relative mx-auto w-full max-w-[54rem]">
        {dragging && <ComposerDropOverlay />}

        {skillsEnabled && command.query !== null && (
          <CommandPalette
            ref={commandPaletteRef}
            provider={preferences.provider}
            projectId={projectId}
            query={command.query}
            onSelect={command.choose}
            onDismiss={command.dismiss}
          />
        )}

        {background && (
          <BackgroundTasks chatId={chatId} tasks={background.tasks} />
        )}
        <SelectedSkillChips
          skills={selectedSkills}
          onRemove={onRemoveSelectedSkill}
        />
        <QueuedPromptList
          queuedPrompts={queuedPrompts}
          onRemove={onRemoveQueued}
        />
        <AttachmentTray
          attachments={attachments}
          onRemove={onRemoveAttachment}
        />

        {/* One card: the prompt gets the full width, controls sit beneath it. */}
        <div
          ref={cardRef}
          data-narrow={narrow ? "true" : "false"}
          className="codex-composer-card mx-3 mb-3 overflow-visible"
          data-working={streaming && !background?.waiting ? "true" : "false"}
        >
          <form
            onSubmit={(event) => {
              event.preventDefault();
              onSend();
            }}
            className="codex-composer-form composer-form flex flex-col px-3 pt-2.5"
          >
            <PromptTextarea
              textareaRef={textareaRef}
              text={text}
              uploading={uploading}
              streaming={streaming}
              disconnected={disconnected}
              onTextChange={command.edit}
              onDismissSuggestions={command.dismiss}
              onPaste={onPaste}
              onSend={onSend}
              onKeyDown={handleCommandKeyDown}
            />

            <div className="codex-composer-control-deck flex min-w-0 items-center gap-1.5 pt-1.5">
              {/* Outside the md-only wrapper below, so a contributed action is
                reachable on a phone too. */}
              <ExtensionSlot
                name={EXTENSION_SLOTS.composerActions}
                projectId={projectId}
              />

              {/* Beside an open pane this wraps as two whole groups, agent then
                execution, never control by control. */}
              <div className="hidden min-w-0 flex-1 flex-wrap items-center gap-x-1.5 gap-y-1 md:flex">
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
                  loadedSkills={loadedSkills}
                  providerLabel={providerLabel}
                  skillsEnabled={skillsEnabled}
                  onSelectSkill={onSelectSkill}
                  onAgentChange={preferenceActions.changeAgent}
                  onRefreshModels={refreshCapabilities}
                />
                {hasExecutionControls && (
                  <ComposerExecutionControls
                    preferences={preferences}
                    preferenceActions={preferenceActions}
                    streaming={streaming}
                    reasoningEffortOptions={reasoningEffortOptions}
                    serviceTierOptions={serviceTierOptions}
                    modeOptions={modeOptions}
                    supportsExecutionPolicies={supportsExecutionPolicies}
                  />
                )}
              </div>

              <button
                type="button"
                onClick={toggleMobileSettings}
                className={`codex-mobile-settings-trigger flex h-8 min-w-0 flex-1 items-center gap-1.5 rounded-control px-2 text-left transition md:hidden
                      ${mobileSettingsOpen ? "bg-accent-blue/[0.14] text-accent-blue" : "text-ink-300 hover:bg-tint-strong"}`}
                aria-label={`${mobileSettingsOpen ? "Hide" : "Show"} composer settings. ${settingsSummary}`}
                aria-controls="mobile-composer-settings"
                aria-expanded={mobileSettingsOpen}
              >
                <ProviderIcon provider={preferences.provider} />
                <span className="min-w-0 flex-1 truncate text-[12px] font-medium">
                  {settingsSummary}
                </span>
                <ChevronDown
                  className={`h-3 w-3 flex-none transition-transform ${mobileSettingsOpen ? "rotate-180" : ""}`}
                  aria-hidden="true"
                />
              </button>

              <AttachButton
                fileInputRef={fileInputRef}
                uploading={uploading}
                disconnected={disconnected}
                unsupported={attachmentsUnsupported}
                onFilesSelected={onFilesSelected}
              />

              <SendControls
                streaming={streaming}
                hasContent={hasContent}
                canSend={canSend}
                disconnected={disconnected}
                onCancel={onCancel}
              />
            </div>
          </form>

          {mobileSettingsOpen && (
            <div
              id="mobile-composer-settings"
              className="codex-mobile-settings-panel border-t border-line px-2.5 pb-2.5 pt-2 md:hidden"
              role="group"
              aria-label="Composer settings"
            >
              <div className="mb-1.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-ink-400">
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
                loadedSkills={loadedSkills}
                providerLabel={providerLabel}
                skillsEnabled={skillsEnabled}
                onSelectSkill={onSelectSkill}
                onAgentChange={preferenceActions.changeAgent}
                onRefreshModels={refreshCapabilities}
              />

              {hasExecutionControls && (
                <>
                  <div className="mb-1.5 mt-2.5 text-[10px] font-semibold uppercase tracking-[0.12em] text-ink-400">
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
    </div>
  );
}
