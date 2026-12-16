import { streamingPresentationFor } from "@/modules/chat/services/web/streamingPresentation.web.ts";

const streamingPresentation = { streamingPresentationFor };

export function useStreamingPresentation() {
  return streamingPresentation;
}
