import { useState } from "react";
import { AnsweredUserInput } from "@/modules/chat/ui/web/interactions/AnsweredUserInput.tsx";
import { ApprovalInteractionForm } from "@/modules/chat/ui/web/interactions/ApprovalInteractionForm.tsx";
import { ElicitationInteractionForm } from "@/modules/chat/ui/web/interactions/ElicitationInteractionForm.tsx";
import { GenericInteractionForm } from "@/modules/chat/ui/web/interactions/GenericInteractionForm.tsx";
import { PermissionInteractionForm } from "@/modules/chat/ui/web/interactions/PermissionInteractionForm.tsx";
import type { InteractionPart } from "@/modules/chat/models/interactions.ts";
import { UserInputInteractionForm } from "@/modules/chat/ui/web/interactions/UserInputInteractionForm.tsx";
import type {
  ChatInteractionIntent,
  ChatInteractionQuestion,
} from "@/modules/chat/models/chatInteraction.ts";
import type { ChatInteractionResponder } from "@/modules/chat/models/chatInteraction.ts";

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
    <section className="my-2 overflow-hidden rounded-xl border border-accent-blue/35 bg-accent-blue/[0.05]">
      <header className="flex items-center justify-between gap-3 border-b border-accent-blue/20 bg-accent-blue/[0.08] px-3 py-2">
        <div className="min-w-0">
          <div className="text-[11px] font-semibold text-accent-blue">
            Agent needs your decision
          </div>
          <div className="truncate font-mono text-[10px] text-ink-400">
            {part.method}
          </div>
        </div>
        <span className="rounded-full border border-line px-2 py-0.5 text-[10px] text-ink-300">
          {submitting && part.status === "pending" ? "sending" : part.status}
        </span>
      </header>
      <div className="p-3">
        {resolvedQuestions.length > 0 ? (
          <AnsweredUserInput
            questions={resolvedQuestions}
            answers={part.answers}
            note={
              part.status === "answered" ? undefined : outcomeNote(part.status)
            }
          />
        ) : part.status !== "pending" ? (
          <p className="text-[12px] text-ink-300">{outcomeNote(part.status)}</p>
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
          <p className="mt-2 text-[11px] text-accent-red">{localError}</p>
        )}
      </div>
    </section>
  );
}

function outcomeNote(status: string): string {
  if (status === "unanswered")
    return "The agent stopped before this was answered. Send a message to continue.";
  return `Request ${status.replaceAll("_", " ")}.`;
}
