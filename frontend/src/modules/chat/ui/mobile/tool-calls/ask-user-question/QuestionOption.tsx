import { Check } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div } from "@/core/ui/mobile/Dom";

export function QuestionOption({
  label,
  description,
  active,
  multi,
  onClick,
}: {
  label: string;
  description?: string;
  active: boolean;
  multi: boolean;
  onClick: () => void;
}) {
  return (
    <Button
      onClick={onClick}
      className={`text-left rounded-md border px-3 py-2.5 min-h-12 ${
        active
          ? "border-accent-blue bg-accent-blue/15"
          : "border-line bg-tint"
      }`}
    >
      <Div className="flex items-start gap-2">
        <Div
          className={`flex-none mt-0.5 w-4 h-4 ${multi ? "rounded-sm" : "rounded-full"}
                     border ${active ? "bg-accent-blue border-accent-blue" : "border-ink-300"}
                     items-center justify-center`}
        >
          {active && <IcoOf as={Check} className="w-3 h-3 text-on-accent" />}
        </Div>
        <Div className="flex-1 min-w-0">
          <Div
            className={`text-[13px] font-medium ${active ? "text-accent-blue" : "text-ink-100"}`}
          >
            {label}
          </Div>
          {description && (
            <Div className="text-[11.5px] text-ink-300 mt-0.5 leading-snug">
              {description}
            </Div>
          )}
        </Div>
      </Div>
    </Button>
  );
}
