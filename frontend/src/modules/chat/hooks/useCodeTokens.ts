import { codeTokens } from "@/modules/chat/services/codeTokens.ts";

const codeHighlight = { codeTokens };

export function useCodeTokens() {
  return codeHighlight;
}
