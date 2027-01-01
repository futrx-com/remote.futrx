import type {
  ChatMeta,
  ChatProvider,
  ResolvedChatMeta,
  SelectedSkill,
} from "@/modules/chat/models/chat.ts";
import type {
  ChatSettings,
  UserSettings,
} from "@/modules/settings/models/settings.ts";
import type { RegisteredSkill } from "@/modules/chat/models/skill.ts";

interface AgentSelection {
  provider: ChatProvider;
  accountId: string;
  model: string;
}

/** The saved preferences new chats start from. */
export type SavedChatPreferences = Pick<
  UserSettings,
  "chat" | "projectChat" | "projectChats"
>;

class ChatPreferenceState {
  /** What a chat starts with in this project, or on the host without one. */
  defaultsFor(
    settings: SavedChatPreferences,
    projectId?: string,
  ): ChatSettings {
    if (!projectId) return settings.chat;
    return settings.projectChats[projectId] ?? settings.projectChat;
  }

  resolveMeta(
    chat: ChatMeta,
    loadedMeta: ChatMeta | null,
    defaults: ChatSettings,
  ): ResolvedChatMeta {
    const baseMeta = loadedMeta ?? chat;
    const selectedSkills = chat.selectedSkills ?? [];
    const loadedSkills = chat.loadedSkills ?? baseMeta.loadedSkills ?? [];
    return {
      ...baseMeta,
      // Workspace chat upserts are the live cross-client source. Prefer their
      // preference fields over the one-time detail fetch so a selection made
      // on another browser is reflected while this chat remains open.
      provider: chat.provider || baseMeta.provider || defaults.provider,
      accountId: chat.accountId ?? baseMeta.accountId ?? "",
      model: chat.model ?? baseMeta.model ?? defaults.model,
      mode: chat.mode || baseMeta.mode || defaults.mode,
      reasoningEffort:
        chat.reasoningEffort ??
        baseMeta.reasoningEffort ??
        defaults.reasoningEffort,
      serviceTier:
        chat.serviceTier ?? baseMeta.serviceTier ?? defaults.serviceTier,
      approvalPolicy:
        chat.approvalPolicy ??
        baseMeta.approvalPolicy ??
        defaults.approvalPolicy,
      sandboxPolicy:
        chat.sandboxPolicy ?? baseMeta.sandboxPolicy ?? defaults.sandboxPolicy,
      selectedSkills,
      loadedSkills,
    };
  }

  /**
   * What changing the agent, account or model writes to the chat and to the
   * saved preferences, or null when nothing changes. Effort and tier belong to
   * a model, and selected skills to a provider, so they reset with them.
   */
  agentChange(current: AgentSelection, next: AgentSelection) {
    if (
      next.provider === current.provider &&
      next.accountId === current.accountId &&
      next.model === current.model
    )
      return null;
    const providerChanged = next.provider !== current.provider;
    const agentChanged = providerChanged || next.model !== current.model;
    const settings = {
      provider: next.provider,
      accountId: next.accountId,
      model: next.model,
      ...(agentChanged ? { reasoningEffort: "", serviceTier: "" } : {}),
    };
    return {
      settings,
      chat: {
        ...settings,
        ...(providerChanged ? { selectedSkills: [] } : {}),
      },
    };
  }

  selectedSkill(
    skill: RegisteredSkill,
    defaultProvider: ChatProvider,
  ): SelectedSkill {
    return {
      name: skill.name,
      command: skill.command || skill.name,
      provider: skill.provider || defaultProvider,
      source: skill.source,
    };
  }

  includesSkill(
    selectedSkills: SelectedSkill[],
    skill: SelectedSkill,
    defaultProvider: ChatProvider,
  ): boolean {
    const key = this.skillKey(skill, defaultProvider);
    return selectedSkills.some(
      (selected) => this.skillKey(selected, defaultProvider) === key,
    );
  }

  /**
   * Reports whether skill is among loadedSkills for its provider, whatever
   * folder it was found in: the agent invokes a skill by its command.
   */
  isLoaded(
    loadedSkills: SelectedSkill[],
    skill: SelectedSkill | RegisteredSkill,
    defaultProvider: ChatProvider,
  ): boolean {
    const key = this.loadedKey(skill, defaultProvider);
    return loadedSkills.some(
      (loaded) => this.loadedKey(loaded, defaultProvider) === key,
    );
  }

  /** Returns the skills of loadedSkills that belong to provider. */
  loadedFor(
    loadedSkills: SelectedSkill[],
    provider: ChatProvider,
  ): SelectedSkill[] {
    return loadedSkills.filter(
      (skill) => (skill.provider || provider) === provider,
    );
  }

  withoutSkill(
    selectedSkills: SelectedSkill[],
    skill: SelectedSkill,
    defaultProvider: ChatProvider,
  ): SelectedSkill[] {
    const key = this.skillKey(skill, defaultProvider);
    return selectedSkills.filter(
      (selected) => this.skillKey(selected, defaultProvider) !== key,
    );
  }

  private loadedKey(
    skill: SelectedSkill | RegisteredSkill,
    defaultProvider: ChatProvider,
  ): string {
    const provider = skill.provider || defaultProvider;
    return `${provider}:${(skill.command || skill.name).trim().toLowerCase()}`;
  }

  private skillKey(
    skill: SelectedSkill | RegisteredSkill,
    defaultProvider: ChatProvider,
  ): string {
    const provider = skill.provider || defaultProvider;
    const command = (skill.command || skill.name).trim().toLowerCase();
    // Remote initially advertises this reserved skill from its built-in
    // catalog, then provisions the same skill into the project workspace.
    // Keep its identity stable across that source transition.
    const source =
      command === "scheduled-tasks" ? "remote" : skill.source || "";
    return `${provider}:${source.toLowerCase()}:${command}`;
  }
}

export const chatPreferenceState = new ChatPreferenceState();
