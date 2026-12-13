import { streamingPresentationFor } from "@/modules/chat/services/streamingPresentation.ts";

const streamingPresentation = { streamingPresentationFor };

export function useStreamingPresentation() {
  return streamingPresentation;
}
