import { type ReactNode } from "react";
import { useEffect, useState } from "react";
import { AlertCircle, ChevronRight, Loader } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export function ToolShell({
  icon,
  label,
  badge,
  status,
  isError,
  defaultOpen,
  revealSignal,
  onOpen,
  loadingResponse,
  children,
}: {
  icon: ReactNode;
  label: ReactNode;
  badge?: string;
  status: "running" | "done";
  isError?: boolean;
  defaultOpen?: boolean;
  /**
   * When this flips to true, the shell opens so newly revealed content
   * (e.g. a full response fetch) is actually visible instead of
   * staying hidden inside a collapsed shell. Afterwards the user can still
   * collapse it manually.
   */
  revealSignal?: boolean;
  onOpen?: () => void;
  loadingResponse?: boolean;
  children?: ReactNode;
}) {
  const [open, setOpen] = useState(!!defaultOpen);
  const expandable = !!children || !!onOpen;
  useEffect(() => {
    if (revealSignal) setOpen(true);
  }, [revealSignal]);
  const running = status === "running";
  return (
    <Div className="min-w-0 text-sm">
      <Button
        accessibilityState={{ expanded: expandable ? open : undefined }}
        onClick={() => {
          if (!open) onOpen?.();
          setOpen((current) => !current);
        }}
        className="rounded-lg flex flex-row items-center gap-2.5 min-h-7 text-[13.5px] text-ink-300 -mx-1.5 w-[calc(100%+0.75rem)] px-1.5 text-left"
      >
        <Span
          className={`items-center justify-center flex-none ${isError ? "text-accent-red" : "text-ink-400"}`}
        >
          {icon}
        </Span>
        <Span
          className={`min-w-0 truncate text-[13px] ${isError ? "text-accent-red" : "text-ink-200"} ${running ? "animate-pulse" : ""}`}
        >
          {label}
        </Span>
        {badge && (
          <Span className="hidden min-w-0 flex-none truncate font-mono text-[11px] text-ink-400">
            {badge}
          </Span>
        )}
        {expandable && (
          <IcoOf
            as={ChevronRight}
            className={`h-3.5 w-3.5 flex-none text-ink-400 ${open ? "rotate-90" : ""}`}
          />
        )}
        <Span className="flex-1" />
        {running || loadingResponse ? (
          <Div className="animate-spin">
            <IcoOf
              as={Loader}
              className="h-3.5 w-3.5 flex-none animate-spin text-ink-400"
            />
          </Div>
        ) : isError ? (
          <IcoOf
            as={AlertCircle}
            className="h-3.5 w-3.5 flex-none text-accent-red"
          />
        ) : null}
      </Button>
      {open && children && (
        <Div
          className={`mb-2 mt-1 max-h-[28rem] overflow-auto rounded-xl border bg-inset ${isError ? "border-accent-red/30" : "border-line"}`}
        >
          {children}
        </Div>
      )}
    </Div>
  );
}
