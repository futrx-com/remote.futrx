// Render agent AskUserQuestion tool calls as a paginated wizard.

import { AnsweredSummary } from "@/modules/chat/ui/mobile/tool-calls/ask-user-question/AnsweredSummary.tsx";
import { OtherAnswerOption } from "@/modules/chat/ui/mobile/tool-calls/ask-user-question/OtherAnswerOption.tsx";
import { QuestionOption } from "@/modules/chat/ui/mobile/tool-calls/ask-user-question/QuestionOption.tsx";
import { QuestionPager } from "@/modules/chat/ui/mobile/tool-calls/ask-user-question/QuestionPager.tsx";
import { QuestionProgress } from "@/modules/chat/ui/mobile/tool-calls/ask-user-question/QuestionProgress.tsx";
import type { AskUserQuestionInput } from "@/modules/chat/models/askUserQuestion.ts";
import { useAskUserQuestion } from "@/modules/chat/hooks/useAskUserQuestion.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

interface Props {
  toolUseId: string;
  chatId: string;
  input: AskUserQuestionInput;
  onSubmit: (text: string) => boolean;
}

export function AskUserQuestion({ toolUseId, input, onSubmit }: Props) {
  const wizard = useAskUserQuestion({ toolUseId, input, onSubmit });
  const question = wizard.currentQuestion;

  if (!wizard.questions.length || !question) return null;
  if (wizard.answered) return <AnsweredSummary answered={wizard.answered} />;

  const multi = !!question.multiSelect;

  return (
    <Div className="my-2 rounded-lg border border-accent-blue/40 bg-accent-blue/5 overflow-hidden">
      <Div className="px-3 py-2 bg-accent-blue/10 text-[11px] text-accent-blue flex items-center justify-between gap-2 border-b border-accent-blue/20">
        <Span>Agent is asking</Span>
        <QuestionProgress
          questions={wizard.questions}
          page={wizard.page}
          total={wizard.total}
          questionAnswered={wizard.questionAnswered}
        />
      </Div>

      <Div className="p-3 space-y-3">
        {question.header && (
          <Div className="inline-block text-[10px] font-mono px-1.5 py-0.5 rounded bg-tint text-ink-200 border border-line">
            {question.header}
          </Div>
        )}
        <Div className="text-[14px] text-ink-100 font-medium leading-snug">
          {question.question}
        </Div>

        <Div className="flex-col gap-2">
          {question.options.map((option, index) => (
            <QuestionOption
              key={index}
              label={option.label}
              description={option.description}
              active={
                wizard.selectedOptions.has(index) && !wizard.isOtherActive
              }
              multi={multi}
              onClick={() => wizard.toggle(wizard.page, index, multi)}
            />
          ))}
          <OtherAnswerOption
            active={wizard.isOtherActive}
            multi={multi}
            value={wizard.otherText}
            onActivate={() => wizard.activateOther(wizard.page, multi)}
            onChange={(value) => wizard.setOtherText(wizard.page, value)}
          />
        </Div>

        {wizard.sendFailed && (
          <Span className="text-[11px] text-accent-red">
            Your answer could not be sent. Check the connection and try again.
          </Span>
        )}
        <QuestionPager
          page={wizard.page}
          total={wizard.total}
          canAdvance={wizard.canAdvance}
          onPageChange={wizard.setPage}
          onSubmit={wizard.submit}
        />
      </Div>
    </Div>
  );
}
