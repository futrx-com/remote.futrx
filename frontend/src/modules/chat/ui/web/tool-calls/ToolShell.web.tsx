import { type ReactNode } from "react";
import { useEffect, useState } from "react";
import { AlertCircle, ChevronRight, Loader } from "@/core/ui/web/icons.web.tsx";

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
    <div
      className="codex-tool-shell min-w-0 text-sm"
      data-open={open && children ? "true" : "false"}
    >
      <button
        type="button"
        aria-expanded={expandable ? open : undefined}
        title={onOpen && !open ? "Open and load full response" : undefined}
        onClick={() => {
          if (!open) onOpen?.();
          setOpen((current) => !current);
        }}
        className="codex-tool-trigger turn-step group -mx-1.5 w-[calc(100%+0.75rem)] px-1.5 text-left"
      >
        <span
          className={`step-icon ${isError ? "text-accent-red" : "text-ink-400"}`}
          data-error={isError ? "true" : undefined}
        >
          {icon}
        </span>
        <span
          className={`min-w-0 truncate text-[13px] ${isError ? "text-accent-red" : "text-ink-200"} ${running ? "shimmer-text" : ""}`}
        >
          {label}
        </span>
        {badge && (
          <span className="hidden min-w-0 flex-none truncate font-mono text-[11px] text-ink-400 sm:block">
            {badge}
          </span>
        )}
        {expandable && (
          <ChevronRight
            className={`h-3.5 w-3.5 flex-none text-ink-400 transition-[transform,opacity] duration-200
                    ${open ? "rotate-90" : "md:opacity-0 md:group-hover:opacity-100 md:group-focus-visible:opacity-100"}`}
            aria-hidden="true"
          />
        )}
        <span className="flex-1" />
        {running || loadingResponse ? (
          <Loader className="h-3.5 w-3.5 flex-none animate-spin text-ink-400" />
        ) : isError ? (
          <AlertCircle className="h-3.5 w-3.5 flex-none text-accent-red" />
        ) : null}
      </button>
      {open && children && (
        <div
          className={`turn-enter mb-2 mt-1 max-h-[28rem] overflow-auto rounded-xl border bg-inset scrollbar-thin
                     ${isError ? "border-accent-red/30" : "border-line"}`}
        >
          {children}
        </div>
      )}
    </div>
  );
}
