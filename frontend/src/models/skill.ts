import type { ChatProvider } from "@/models/chat.ts";

export interface RegisteredSkill {
  name: string;
  command?: string;
  description?: string;
  provider: ChatProvider;
  source?: "user" | "system" | "plugin" | string;
}

