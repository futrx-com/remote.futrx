import { useMermaidDiagram } from "@/modules/chat/hooks/useMermaidDiagram.ts";
import { AlertTriangle } from "@/core/ui/icons.tsx";

export function MermaidBlock({
  source,
  idHint,
}: {
  source: string;
  idHint?: string;
}) {
  const { ref, outcome } = useMermaidDiagram(source);

  if (outcome.status === "rendered" && outcome.svg) {
    return (
      <div
        ref={ref}
        class="my-3 overflow-x-auto touch-scroll-x rounded-lg border border-line bg-surface p-4 flex justify-center"
        data-testid="mermaid-block"
        aria-label={idHint ? `${idHint} diagram` : "Mermaid diagram"}
      >
        <div
          class="mermaid-svg-host max-w-full [&_svg]:max-w-full"
          // Safe: produced by mermaid.render with strict securityLevel.
          dangerouslySetInnerHTML={{ __html: outcome.svg }}
        />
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
      class="my-3 flex h-32 items-center justify-center rounded-lg border border-line border-dashed bg-tint text-[12.5px] text-ink-300"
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
    <div class="my-3 rounded-lg border border-accent-red/35 overflow-hidden">
      <div class="flex items-center gap-1.5 bg-accent-red/15 px-3 py-1.5 text-[11.5px] text-accent-red">
        <AlertTriangle class="h-3.5 w-3.5" /> Diagram failed to render ({error}
        ).
      </div>
      <pre
        dir="ltr"
        class="md-code overflow-x-auto touch-scroll-x p-3 text-[12.5px] leading-relaxed font-mono text-left bg-surface/70"
      >
        <code dir="ltr">{source}</code>
      </pre>
    </div>
  );
}
