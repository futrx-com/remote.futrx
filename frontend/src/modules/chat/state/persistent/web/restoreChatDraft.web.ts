import { chatComposerSessionStore } from "@/modules/chat/state/persistent/web/composerSessionStore.web.ts";

export function restoreChatDraft(id: string, text: string) {
  const drafts = chatComposerSessionStore.getState();
  if (!(drafts.drafts.get(id) ?? "").trim()) drafts.setDraft(id, text);
}
