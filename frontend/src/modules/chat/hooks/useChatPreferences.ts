import type {
  ChatMeta,
  ApprovalPolicy,
  ChatMode,
  ChatProvider,
  ReasoningEffort,
  SelectedSkill,
  ServiceTier,
  SandboxPolicy,
} from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";
import { useUserSettingsContext } from "@/modules/settings/hooks/useUserSettingsContext.ts";
import { chatPreferenceState } from "@/modules/chat/services/chatPreferenceState.ts";
import { useChatMetaActions } from "@/modules/chat/hooks/useChatMetaActions.ts";

export function useChatPreferences({
  chat,
  loadedMeta,
  refreshMeta,
}: {
  chat: ChatMeta;
  loadedMeta: ChatMeta | null;
  refreshMeta: () => Promise<void>;
}) {
  const { settings, setChatSettings } = useUserSettingsContext();
  const preferenceScope = chat.projectId ? "project" : "host";
  const defaults =
    preferenceScope === "project" ? settings.projectChat : settings.chat;
  const displayMeta = chatPreferenceState.resolveMeta(
    chat,
    loadedMeta,
    defaults,
  );
  const displayProvider = displayMeta.provider;
  const displayModel = displayMeta.model;
  const displayMode = displayMeta.mode;
  const selectedSkills = displayMeta.selectedSkills || [];
  const loadedSkills = chatPreferenceState.loadedFor(
    displayMeta.loadedSkills || [],
    displayProvider,
  );
  const metaActions = useChatMetaActions({ chatId: chat.id, refreshMeta });

  function changeAgent(
    provider: ChatProvider,
    accountId: string,
    model: string,
  ) {
    if (
      provider === displayProvider &&
      accountId === displayMeta.accountId &&
      model === displayModel
    )
      return;
    const providerChanged = provider !== displayProvider;
    const agentChanged = providerChanged || model !== displayModel;
    metaActions.applyMeta({
      provider,
      accountId,
      model,
      ...(agentChanged ? { reasoningEffort: "", serviceTier: "" } : {}),
      ...(providerChanged ? { selectedSkills: [] } : {}),
    });
    void setChatSettings(preferenceScope, {
      provider,
      accountId,
      model,
      ...(agentChanged ? { reasoningEffort: "", serviceTier: "" } : {}),
    });
  }

  function selectSkill(skill: RegisteredSkill) {
    const next = chatPreferenceState.selectedSkill(skill, displayProvider);
    if (
      chatPreferenceState.includesSkill(
        selectedSkills,
        next,
        displayProvider,
      ) ||
      chatPreferenceState.isLoaded(loadedSkills, next, displayProvider)
    )
      return;
    metaActions.applyMeta({ selectedSkills: [...selectedSkills, next] });
  }

  function removeSelectedSkill(skill: SelectedSkill) {
    metaActions.applyMeta({
      selectedSkills: chatPreferenceState.withoutSkill(
        selectedSkills,
        skill,
        displayProvider,
      ),
    });
  }

  function changeMode(
    mode: ChatMode,
    modelPreset?: string,
    reasoningPreset?: string,
  ) {
    const patch = {
      mode,
      ...(modelPreset ? { model: modelPreset } : {}),
      ...(reasoningPreset ? { reasoningEffort: reasoningPreset } : {}),
    };
    metaActions.applyMeta(patch);
    void setChatSettings(preferenceScope, patch);
  }

  function changeReasoningEffort(reasoningEffort: ReasoningEffort) {
    metaActions.applyMeta({ reasoningEffort });
    void setChatSettings(preferenceScope, { reasoningEffort });
  }

  function changeServiceTier(serviceTier: ServiceTier) {
    metaActions.applyMeta({ serviceTier });
    void setChatSettings(preferenceScope, { serviceTier });
  }

  function changeApprovalPolicy(approvalPolicy: ApprovalPolicy) {
    metaActions.applyMeta({ approvalPolicy });
    void setChatSettings(preferenceScope, { approvalPolicy });
  }

  function changeSandboxPolicy(sandboxPolicy: SandboxPolicy) {
    metaActions.applyMeta({ sandboxPolicy });
    void setChatSettings(preferenceScope, { sandboxPolicy });
  }

  return {
    displayMeta,
    displayMode,
    selectedSkills,
    loadedSkills,
    changeAgent,
    changeMode,
    changeReasoningEffort,
    changeServiceTier,
    changeApprovalPolicy,
    changeSandboxPolicy,
    selectSkill,
    removeSelectedSkill,
  };
}
