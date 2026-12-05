import type { PromptOutcome, QueuedPrompt } from "../../../models/chat";

// This is display and acknowledgement state only. The browser does not
// choose which queued prompt to dispatch.
class PromptQueueState {
  hasWaitingPrompt(prompts: QueuedPrompt[]): boolean {
    return prompts.some((prompt) => !prompt.failed && !prompt.stale && !prompt.localDraft);
  }

  resolveAttempt(
    requestID: string,
    outcome: PromptOutcome | null,
    prompts: QueuedPrompt[],
    acceptedIDs: string[],
  ): "accepted" | "rejected" | "unknown" {
    if (acceptedIDs.includes(requestID) || prompts.some((prompt) => prompt.id === requestID)) {
      return "accepted";
    }
    if (outcome?.clientId !== requestID) return "unknown";
    return outcome.accepted ? "accepted" : "rejected";
  }
}

export const promptQueueState = new PromptQueueState();
