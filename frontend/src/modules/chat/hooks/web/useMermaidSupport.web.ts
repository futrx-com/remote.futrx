import {
  isMermaidLanguage,
  isChunkLoadError,
} from "@/modules/chat/services/web/mermaidSupport.web.ts";

const mermaidSupport = { isMermaidLanguage, isChunkLoadError };

export function useMermaidSupport() {
  return mermaidSupport;
}
