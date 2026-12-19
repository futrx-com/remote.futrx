import type { ChatInteractionQuestion } from "@/modules/chat/models/chatInteraction.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

/**
 * A resolved requestUserInput card: each question the agent asked, with the
 * answer the user gave. Answers are only as complete as the transcript: secret
 * answers are never saved, and chats from before answers were recorded have
 * none.
 */
export function AnsweredUserInput({
  questions,
  answers,
  note,
}: {
  questions: ChatInteractionQuestion[];
  answers?: Record<string, string[]>;
  /** Shown under the questions when the request ended without an answer. */
  note?: string;
}) {
  return (
    <Div className="space-y-3">
      {questions.map((question, index) => {
        const id = question.id || String(index);
        const answer = (answers?.[id] ?? [])
          .filter((value) => value.trim())
          .join(", ");
        return (
          <Div key={id} className="space-y-1.5">
            <Span className="text-[13px] font-medium leading-snug text-ink-100">
              {question.header && (
                <Span className="mr-2 font-mono text-[10px] text-ink-400">
                  {question.header}
                </Span>
              )}
              {question.question || "The agent requested input"}
            </Span>
            {question.isSecret ? (
              <Span className="text-[12px] italic text-ink-400">
                Secret answer, not saved to chat history
              </Span>
            ) : answer ? (
              <Span className="inline-block rounded-control border border-accent-blue/40 bg-accent-blue/10 px-2.5 py-1.5 text-[12px] text-ink-100">
                {answer}
              </Span>
            ) : (
              <Span className="text-[12px] italic text-ink-400">
                No answer recorded
              </Span>
            )}
          </Div>
        );
      })}
      {note && <Span className="text-[12px] text-ink-300">{note}</Span>}
    </Div>
  );
}
