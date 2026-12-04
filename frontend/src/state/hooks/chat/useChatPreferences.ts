import { useStore } from "zustand";
import { chatComposerSessionStore } from "../../stores/chat/composerSessionStore";
import type {
  ChatMeta,
  ApprovalPolicy,
  ChatMode,
  ChatProvider,
  ReasoningEffort,
  SelectedSkill,
  ServiceTier,
  SandboxPolicy,
} from "../../../models/chat";
import type { RegisteredSkill } from "../../../models/skill";
import { useUserSettingsContext } from "../../context/UserSettingsContext";
import { chatPreferenceState } from "./chatPreferenceState";
import { useChatMetaActions } from "./useChatMetaActions";

const noSkills: SelectedSkill[] = [];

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
  const defaults = preferenceScope === "project" ? settings.projectChat : settings.chat;
  const displayMeta = chatPreferenceState.resolveMeta(chat, loadedMeta, defaults);
  const displayProvider = displayMeta.provider;
  const displayModel = displayMeta.model;
  const displayMode = displayMeta.mode;
  const draftSkills = useStore(chatComposerSessionStore, (state) => state.draftSkills.get(chat.id) ?? noSkills);
  const selectedSkills = draftSkills.filter((skill) => skill.provider === displayProvider);
  function setSkills(skills: SelectedSkill[]) {
    chatComposerSessionStore.getState().setDraftSkills(chat.id, skills);
  }
  const metaActions = useChatMetaActions({ chatId: chat.id, refreshMeta });

  function changeAgent(provider: ChatProvider, accountId: string, model: string) {
    if (
      provider === displayProvider
      && accountId === displayMeta.accountId
      && model === displayModel
    ) return;
    const providerChanged = provider !== displayProvider;
    const agentChanged = providerChanged || model !== displayModel;
    if (providerChanged) setSkills([]);
    metaActions.applyMeta({
      provider,
      accountId,
      model,
      ...(agentChanged ? { reasoningEffort: "", serviceTier: "" } : {}),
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
    if (chatPreferenceState.includesSkill(selectedSkills, next, displayProvider)) return;
    setSkills([...selectedSkills, next]);
  }

  function removeSelectedSkill(skill: SelectedSkill) {
    setSkills(chatPreferenceState.withoutSkill(selectedSkills, skill, displayProvider));
  }

  function changeMode(mode: ChatMode, modelPreset?: string, reasoningPreset?: string) {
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
    changeAgent,
    changeMode,
    changeReasoningEffort,
    changeServiceTier,
    changeApprovalPolicy,
    changeSandboxPolicy,
    clearSelectedSkills: () => setSkills([]),
    selectSkill,
    removeSelectedSkill,
  };
}
