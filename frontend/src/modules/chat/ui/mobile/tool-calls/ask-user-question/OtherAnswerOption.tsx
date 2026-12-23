import { Check } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div, Input } from "@/core/ui/mobile/Dom";

export function OtherAnswerOption({
  active,
  multi,
  value,
  onActivate,
  onChange,
}: {
  active: boolean;
  multi: boolean;
  value: string;
  onActivate: () => void;
  onChange: (value: string) => void;
}) {
  return (
    <Button
      onClick={onActivate}
      className={`text-left rounded-md border px-3 py-2.5 min-h-12 ${
        active
          ? "border-accent-blue bg-accent-blue/15"
          : "border-line border-dashed bg-tint"
      }`}
    >
      <Div className="flex items-start gap-2">
        <Div
          className={`flex-none mt-0.5 w-4 h-4 ${multi ? "rounded-sm" : "rounded-full"} border ${active ? "bg-accent-blue border-accent-blue" : "border-ink-300"} items-center justify-center`}
        >
          {active && <IcoOf as={Check} className="w-3 h-3 text-on-accent" />}
        </Div>
        <Div className="flex-1 min-w-0">
          <Div
            className={`text-[13px] font-medium ${active ? "text-accent-blue" : "text-ink-200"}`}
          >
            Other (write your own)
          </Div>
          {active && (
            <Input
              multiline
              numberOfLines={2}
              autoFocus
              value={value}
              onChangeText={onChange}
              placeholder="Your custom answer"
              className="mt-2 w-full bg-inset border border-line rounded-md text-ink-100 text-[13px] px-2 py-1 align-top"
            />
          )}
        </Div>
      </Div>
    </Button>
  );
}
