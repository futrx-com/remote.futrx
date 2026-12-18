import { createPortal } from "react-dom";
import { SafeArea } from "@/core/ui/web/SafeArea.web.tsx";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";
import { ZoomViewport } from "@/modules/chat/ui/web/files/ZoomViewport.web.tsx";
import { useMermaidDiagram } from "@/modules/chat/hooks/useMermaidDiagram.web.ts";
import { useState } from "react";
import { CopyButton } from "@/modules/chat/ui/web/messages/CopyButton.web.tsx";
import { AlertTriangle, Maximize, X } from "@/core/ui/web/icons.web.tsx";

export function MermaidBlock({
  source,
  idHint,
}: {
  source: string;
  idHint?: string;
}) {
  const { ref, outcome } = useMermaidDiagram(source);
  const [expanded, setExpanded] = useState(false);

  useDismissShortcut(() => setExpanded(false), { enabled: expanded });

  if (outcome.status === "rendered" && outcome.svg) {
    const viewer = (
      <>
        <div
          dir="ltr"
          className={`flex flex-none items-center justify-end gap-1 px-2 pt-2 ${expanded ? "mobile-fixed-header z-10" : ""}`}
        >
          <CopyButton
            className={expanded ? "max-md:size-10" : undefined}
            label="Copy diagram source"
            text={() => source}
          />
          <button
            type="button"
            className="grid size-7 max-md:size-10 place-items-center rounded-lg text-ink-200 hover:bg-tint-strong"
            aria-label={expanded ? "Collapse diagram" : "Expand diagram"}
            aria-expanded={expanded}
            onClick={(event) => {
              event.stopPropagation();
              setExpanded(!expanded);
            }}
          >
            {expanded ? (
              <X className="size-5" />
            ) : (
              <Maximize className="size-4" />
            )}
          </button>
        </div>
        <ZoomViewport diagram={expanded ? "fullscreen" : "inline"} key={source}>
          <div
            className="mermaid-svg-host md:pr-32 flex h-full w-full items-center justify-center p-3 [&_svg]:!h-full [&_svg]:!w-full [&_svg]:!max-w-full"
            dangerouslySetInnerHTML={{ __html: outcome.svg }}
          />
        </ZoomViewport>
      </>
    );
    return (
      <div
        ref={ref}
        className="my-3 overflow-hidden rounded-lg border border-line bg-surface"
        data-testid="mermaid-block"
        aria-label={idHint ? `${idHint} diagram` : "Mermaid diagram"}
      >
        <div
          className="flex flex-col"
          style={{ height: "clamp(280px, 42dvh, 480px)" }}
        >
          {expanded
            ? createPortal(
                <SafeArea
                  edges={["left", "right", "bottom"]}
                  className="mermaid-viewer safe-top fixed inset-0 z-[70] flex flex-col bg-surface"
                  role="dialog"
                  aria-modal="true"
                  aria-label="Mermaid diagram"
                >
                  <div
                    aria-hidden="true"
                    className="mermaid-tint-edge"
                    style={{ backgroundColor: "transparent" }}
                  />
                  {viewer}
                </SafeArea>,
                document.body,
              )
            : viewer}
        </div>
      </div>
    );
  }

  if (outcome.status === "error") {
    return (
      <MermaidFallback
        source={source}
        error={outcome.error ?? "Unknown error"}
      />
    );
  }

  return (
    <div
      ref={ref}
      className="my-3 flex h-32 items-center justify-center rounded-lg border border-line border-dashed bg-tint text-[12.5px] text-ink-300"
      data-testid="mermaid-block-pending"
    >
      {outcome.status === "loading"
        ? "Rendering diagram…"
        : "Diagram will render when visible"}
    </div>
  );
}

function MermaidFallback({ source, error }: { source: string; error: string }) {
  // Mermaid render failed — fall back to the source as a code block so the
  // content is still legible.
  return (
    <div className="my-3 rounded-lg border border-accent-red/35 overflow-hidden">
      <div className="flex items-center gap-1.5 bg-accent-red/15 px-3 py-1.5 text-[11.5px] text-accent-red">
        <AlertTriangle className="h-3.5 w-3.5" /> Diagram failed to render (
        {error}
        ).
      </div>
      <pre
        dir="ltr"
        className="md-code overflow-x-auto touch-scroll-x p-3 text-[12.5px] leading-relaxed font-mono text-left bg-surface/70"
      >
        <code dir="ltr">{source}</code>
      </pre>
    </div>
  );
}
