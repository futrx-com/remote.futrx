import { useBidi } from "@/modules/chat/hooks/useBidi.ts";
import { useState } from "react";
import { Brain, ChevronRight } from "@/core/ui/web/icons.web.tsx";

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
    <div className="min-w-0">
      <button
        type="button"
        aria-expanded={open}
        onClick={() => setOpen((current) => !current)}
        className="turn-step group -mx-1.5 rounded-lg px-1.5 text-left transition-colors hover:text-ink-100"
      >
        <span className="step-icon text-ink-400" aria-hidden="true">
          <Brain className="h-4 w-4" />
        </span>
        <span className={active ? "shimmer-text font-medium" : ""}>
          {active ? "Thinking" : "Thought"}
        </span>
        <ChevronRight
          className={`h-3.5 w-3.5 flex-none text-ink-400 transition-[transform,opacity] duration-200
                  ${open ? "rotate-90" : "opacity-0 group-hover:opacity-100 group-focus-visible:opacity-100"}`}
          aria-hidden="true"
        />
      </button>
      {open && (
        <div
          dir={dir}
          style={{ unicodeBidi: "plaintext" }}
          className={`turn-enter ml-[7px] mt-1 whitespace-pre-wrap border-l border-line-strong py-1 pl-4 text-[13px] leading-[1.65] text-ink-300 [overflow-wrap:anywhere] ${align}`}
          aria-busy={active}
        >
          {text}
        </div>
      )}
    </div>
  );
}
