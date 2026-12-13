import type { AssistantMessagePart } from "@/modules/chat/models/chatMessage.ts";
import type { ChatInteractionIntent } from "@/modules/chat/models/chatInteraction.ts";

export type InteractionPart = Extract<
  AssistantMessagePart,
  { kind: "interaction" }
>;

export interface InteractionFormProps {
  input: Record<string, unknown>;
  disabled: boolean;
  onSubmit: (intent: ChatInteractionIntent) => void;
}
