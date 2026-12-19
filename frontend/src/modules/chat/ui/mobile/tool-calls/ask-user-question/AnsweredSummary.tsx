import { useAnsweredText } from "@/modules/chat/hooks/useAnsweredText.ts";
import { Check } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Div } from "@/core/ui/mobile/Dom";

export function AnsweredSummary({ answered }: { answered: string }) {
  const { answeredText } = useAnsweredText();

  const pairs = answeredText.parse(answered);
  return (
    <Div className="my-2 rounded-lg border border-line bg-tint p-3 text-sm">
      <Div className="flex items-center gap-2 text-ink-300 text-[11px] mb-1.5">
        <IcoOf as={Check} className="w-3 h-3 text-accent-green" /> Answered
      </Div>
      {pairs ? (
        <Div className="space-y-2.5">
          {pairs.map((pair, index) => (
            <Div key={index} className="space-y-0.5">
              <Div className="text-ink-100 text-[13px] font-medium">
                {pair.question}
              </Div>
              <Div className="text-ink-200 text-[13px]">
                {pair.answer || "No answer"}
              </Div>
            </Div>
          ))}
        </Div>
      ) : (
        <Div className="text-ink-200 text-[13px]">{answered}</Div>
      )}
    </Div>
  );
}
