import { streamingPresentationFor } from "@/modules/chat/services/streamingPresentation.web.ts";

const streamingPresentation = { streamingPresentationFor };

export function useStreamingPresentation() {
  return streamingPresentation;
}
