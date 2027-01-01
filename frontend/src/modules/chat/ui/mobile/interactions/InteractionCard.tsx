import { useState } from "react";
import { AnsweredUserInput } from "@/modules/chat/ui/mobile/interactions/AnsweredUserInput.tsx";
import { ApprovalInteractionForm } from "@/modules/chat/ui/mobile/interactions/ApprovalInteractionForm.tsx";
import { ElicitationInteractionForm } from "@/modules/chat/ui/mobile/interactions/ElicitationInteractionForm.tsx";
import { GenericInteractionForm } from "@/modules/chat/ui/mobile/interactions/GenericInteractionForm.tsx";
import { PermissionInteractionForm } from "@/modules/chat/ui/mobile/interactions/PermissionInteractionForm.tsx";
import type { InteractionPart } from "@/modules/chat/models/interactions.ts";
import { UserInputInteractionForm } from "@/modules/chat/ui/mobile/interactions/UserInputInteractionForm.tsx";
import type {
  ChatInteractionIntent,
  ChatInteractionQuestion,
} from "@/modules/chat/models/chatInteraction.ts";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

export function InteractionCard({
  part,
  onRespond,
}: {
  part: InteractionPart;
  onRespond?: ChatInteractionResponder;
}) {
  const [submitting, setSubmitting] = useState(false);
  const [localError, setLocalError] = useState("");
  // A resolved question card keeps its questions on screen, so the transcript
  // still shows what the agent asked and what was answered.
  const resolvedQuestions =
    part.status !== "pending" &&
    part.interactionKind === "user_input" &&
    Array.isArray(part.input.questions)
      ? (part.input.questions as ChatInteractionQuestion[])
      : [];

  function respond(intent: ChatInteractionIntent) {
    if (!onRespond || submitting || part.status !== "pending") return;
    if (!onRespond(part.id, part.method, intent)) {
      setLocalError(
        "The interaction response could not be sent. Check the connection and retry.",
      );
      return;
    }
    setLocalError("");
    setSubmitting(true);
  }

  return (
    <Div className="my-2 overflow-hidden rounded-xl border border-accent-blue/35 bg-accent-blue/[0.05]">
      <Div className="flex items-center justify-between gap-3 border-b border-accent-blue/20 bg-accent-blue/[0.08] px-3 py-2">
        <Div className="min-w-0">
          <Div className="text-[11px] font-semibold text-accent-blue">
            Agent needs your decision
          </Div>
          <Div className="truncate font-mono text-[10px] text-ink-400">
            {part.method}
          </Div>
        </Div>
        <Span className="rounded-full border border-line px-2 py-0.5 text-[10px] text-ink-300">
          {submitting && part.status === "pending" ? "sending" : part.status}
        </Span>
      </Div>
      <Div className="p-3">
        {resolvedQuestions.length > 0 ? (
          <AnsweredUserInput
            questions={resolvedQuestions}
            answers={part.answers}
            note={
              part.status === "answered" ? undefined : outcomeNote(part.status)
            }
          />
        ) : part.status !== "pending" ? (
          <Span className="text-[12px] text-ink-300">
            {outcomeNote(part.status)}
          </Span>
        ) : part.interactionKind === "user_input" ? (
          <UserInputInteractionForm
            input={part.input}
            disabled={submitting}
            onSubmit={respond}
          />
        ) : part.interactionKind === "approval" ? (
          <ApprovalInteractionForm
            input={part.input}
            disabled={submitting}
            supportsCancellation={part.supportsCancellation}
            onSubmit={respond}
          />
        ) : part.interactionKind === "permission" ? (
          <PermissionInteractionForm
            input={part.input}
            disabled={submitting}
            onSubmit={respond}
          />
        ) : part.interactionKind === "elicitation" ? (
          <ElicitationInteractionForm
            input={part.input}
            disabled={submitting}
            onSubmit={respond}
          />
        ) : (
          <GenericInteractionForm
            input={part.input}
            disabled={submitting}
            onSubmit={respond}
          />
        )}
        {localError && (
          <Span className="mt-2 text-[11px] text-accent-red">{localError}</Span>
        )}
      </Div>
    </Div>
  );
}

function outcomeNote(status: string): string {
  if (status === "unanswered")
    return "The agent stopped before this was answered. Send a message to continue.";
  return `Request ${status.replaceAll("_", " ")}.`;
}
