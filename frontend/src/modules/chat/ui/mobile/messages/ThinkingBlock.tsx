import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useState } from "react";
import { Brain, ChevronRight } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export function ThinkingBlock({
  text,
  active,
}: {
  text: string;
  active: boolean;
}) {
  const { getTextDirection, getTextAlignClass } = useBidi();

  const [open, setOpen] = useState(false);
  const dir = getTextDirection(text);
  const align = getTextAlignClass(text);

  return (
    <Div className="min-w-0">
      <Button
        accessibilityState={{ expanded: open }}
        onClick={() => setOpen((current) => !current)}
        className="flex flex-row items-center gap-2.5 min-h-7 text-[13.5px] text-ink-300 -mx-1.5 rounded-lg px-1.5 text-left"
      >
        <Span className="items-center justify-center flex-none text-ink-400">
          <IcoOf as={Brain} className="h-4 w-4" />
        </Span>
        <Span className={active ? "animate-pulse font-medium" : ""}>
          {active ? "Thinking" : "Thought"}
        </Span>
        <IcoOf
          as={ChevronRight}
          className={`h-3.5 w-3.5 flex-none text-ink-400 ${open ? "rotate-90" : "opacity-0"}`}
        />
      </Button>
      {open && (
        <Div
          className={`ml-[7px] mt-1 border-l border-line-strong py-1 pl-4 text-[13px] leading-[1.65] text-ink-300 ${align}`}
        >
          {text}
        </Div>
      )}
    </Div>
  );
}
