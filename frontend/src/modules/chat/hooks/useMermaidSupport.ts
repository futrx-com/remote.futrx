import {
  isMermaidLanguage,
  isChunkLoadError,
} from "@/modules/chat/services/mermaidSupport.ts";

const mermaidSupport = { isMermaidLanguage, isChunkLoadError };

export function useMermaidSupport() {
  return mermaidSupport;
}
