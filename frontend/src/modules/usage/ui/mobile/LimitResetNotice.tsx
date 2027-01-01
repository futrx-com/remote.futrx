import { ScrollView } from "react-native";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useLimitResetNotice } from "@/modules/usage/hooks/useLimitResetNotice.ts";

/** Tells an administrator about limit resets that became available. */
export function LimitResetNotice({ onOpen }: { onOpen: () => void }) {
  const { items, dismiss } = useLimitResetNotice();
  if (items.length === 0) return null;

  return (
    <Div
      accessibilityLabel="Limit resets available"
      className="mx-3 mb-2 rounded-panel border border-line bg-raised p-3.5"
    >
      <Div className="flex items-center gap-2">
        <Ico name="RotateCcw" className="h-4 w-4 text-ink-50" />
        <Span className="text-sm font-semibold text-ink-50">
          Limit resets available
        </Span>
      </Div>
      <ScrollView style={{ maxHeight: 160 }} className="mt-1.5">
        <Div className="gap-1.5">
          {items.map((item) => (
            <Div key={item.key}>
              <Span className="text-xs leading-4 font-medium text-ink-100">
                {item.account}
              </Span>
              <Span className="text-xs leading-4 text-ink-300">
                {item.summary}
              </Span>
            </Div>
          ))}
        </Div>
      </ScrollView>
      <Div className="mt-3 flex gap-2">
        <Button
          onClick={dismiss}
          className="flex h-11 flex-1 items-center justify-center rounded-full text-xs font-medium text-ink-300"
        >
          Dismiss
        </Button>
        <Button
          onClick={onOpen}
          className="flex h-11 flex-1 items-center justify-center rounded-full bg-tint-strong text-xs font-medium text-ink-50"
        >
          View resets
        </Button>
      </Div>
    </Div>
  );
}
