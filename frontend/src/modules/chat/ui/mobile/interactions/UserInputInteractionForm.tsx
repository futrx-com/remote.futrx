import { useState } from "react";
import type { ChatInteractionQuestion } from "@/modules/chat/models/chatInteraction.ts";
import { DecisionButton } from "@/modules/chat/ui/mobile/interactions/InteractionControls.tsx";
import type { InteractionFormProps } from "@/modules/chat/models/interactions.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";

export function UserInputInteractionForm({
  input,
  disabled,
  onSubmit,
}: InteractionFormProps) {
  const questions = Array.isArray(input.questions)
    ? (input.questions as ChatInteractionQuestion[])
    : [];
  const [answers, setAnswers] = useState<Record<string, string>>({});
  const complete =
    questions.length > 0 &&
    questions.every((question, index) => {
      const id = question.id || String(index);
      return (answers[id] || "").trim().length > 0;
    });

  function submit() {
    const encoded: Record<string, string[]> = {};
    questions.forEach((question, index) => {
      const id = question.id || String(index);
      encoded[id] = [(answers[id] || "").trim()];
    });
    onSubmit({ kind: "answer_questions", answers: encoded });
  }

  return (
    <Div className="space-y-4">
      {typeof input.autoResolutionMs === "number" && (
        <Span className="text-[10px] text-ink-400">
          The agent may auto-resolve this request after{" "}
          {Math.ceil(input.autoResolutionMs / 1000)} seconds.
        </Span>
      )}
      {questions.map((question, index) => {
        const id = question.id || String(index);
        const options = Array.isArray(question.options) ? question.options : [];
        return (
          <Div key={id} className="space-y-2">
            <Span className="text-[13px] font-medium leading-snug text-ink-100">
              {question.header && (
                <Span className="mr-2 font-mono text-[10px] text-ink-400">
                  {question.header}
                </Span>
              )}
              {question.question || "The agent is requesting input"}
            </Span>
            {options.length > 0 && (
              <Div className="flex-col gap-1.5">
                {options.map((option, optionIndex) => (
                  <Button
                    key={`${id}-${optionIndex}`}
                    onClick={() =>
                      setAnswers((current) => ({
                        ...current,
                        [id]: option.label || "",
                      }))
                    }
                    className={`rounded-control border px-2.5 py-2 text-left text-[12px] ${answers[id] === option.label ? "border-accent-blue bg-accent-blue/10 text-ink-100" : "border-line bg-surface text-ink-200"}`}
                  >
                    <Span className="block font-medium">{option.label}</Span>
                    {option.description && (
                      <Span className="mt-0.5 block text-[10px] text-ink-400">
                        {option.description}
                      </Span>
                    )}
                  </Button>
                ))}
              </Div>
            )}
            {(options.length === 0 || question.isOther) && (
              <Input
                secureTextEntry={Boolean(question.isSecret)}
                editable={!disabled}
                value={answers[id] || ""}
                autoComplete="off"
                autoCapitalize="none"
                placeholder={
                  question.isSecret
                    ? "Secret answer (not saved to chat history)"
                    : "Type an answer"
                }
                onChangeText={(text) =>
                  setAnswers((current) => ({ ...current, [id]: text }))
                }
                className="h-9 w-full rounded-control border border-line bg-canvas px-2.5 text-[12px] text-ink-100"
              />
            )}
          </Div>
        );
      })}
      <DecisionButton disabled={disabled || !complete} onClick={submit}>
        Send answers
      </DecisionButton>
    </Div>
  );
}
