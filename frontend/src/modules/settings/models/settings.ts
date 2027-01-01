import type {
  ApprovalPolicy,
  ChatMode,
  ChatProvider,
  ReasoningEffort,
  SandboxPolicy,
  ServiceTier,
} from "@/modules/chat/models/chat.ts";

export type AppearanceTheme = "system" | "dark" | "light";

/** How large text is on this device; other devices keep their own choice. */
export type TextSize = "small" | "default" | "large";

interface AppearanceSettings {
  theme: AppearanceTheme;
}

export interface ChatSettings {
  provider: ChatProvider;
  accountId: string;
  model: string;
  mode: ChatMode;
  reasoningEffort: ReasoningEffort;
  serviceTier: ServiceTier;
  approvalPolicy: ApprovalPolicy;
  sandboxPolicy: SandboxPolicy;
}

export interface UserSettings {
  appearance: AppearanceSettings;
  /** Preferences for loose chats running on the host. */
  chat: ChatSettings;
  /** Preferences for chats in a project without its own, and the last ones
   *  chosen in any project. */
  projectChat: ChatSettings;
  /** The last preferences chosen in each project, by project ID. */
  projectChats: Record<string, ChatSettings>;
  updatedAt?: number;
}

export interface UpdateUserSettingsInput {
  appearance?: Partial<AppearanceSettings>;
  chat?: Partial<ChatSettings>;
  projectChat?: Partial<ChatSettings>;
  projectChats?: Record<string, Partial<ChatSettings>>;
}
