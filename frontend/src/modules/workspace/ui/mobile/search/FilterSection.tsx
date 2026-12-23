import { useState, type ReactNode } from "react";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function FilterSection({
  title,
  children,
  count = 0,
  initiallyOpen = false,
  clear,
}: {
  title: string;
  children: ReactNode;
  count?: number;
  initiallyOpen?: boolean;
  clear?: () => void;
}) {
  const [open, setOpen] = useState(initiallyOpen);
  return (
    <Div className="border-b border-line">
      <Div className="flex items-center px-2">
        <Button
          className="flex flex-1 items-center gap-2 py-2.5 text-xs font-semibold text-ink-100"
          onClick={() => setOpen(!open)}
          accessibilityState={{ expanded: open }}
        >
          <Ico
            name={open ? "ChevronDown" : "ChevronRight"}
            className="h-3 w-3 text-ink-400"
          />
          <Span>{title}</Span>
          {!!count && <Span className="text-accent-blue">{count}</Span>}
        </Button>
        {!!count && clear && (
          <Button
            onClick={clear}
            label={`Clear ${title}`}
            className="px-2 py-2 text-xs text-ink-300"
          >
            Clear
          </Button>
        )}
      </Div>
      {open && <Div className="gap-1 px-2 pb-2">{children}</Div>}
    </Div>
  );
}
