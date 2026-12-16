import { useEffect, useId, useMemo, useRef, useState } from "preact/hooks";
import { useChunkReloadGuard } from "@/modules/chat/hooks/web/useChunkReloadGuard.web.ts";
import { useMermaidSupport } from "@/modules/chat/hooks/web/useMermaidSupport.web.ts";

// A `flowchart` / `sequenceDiagram` / etc. block lifted out of the assistant
// markdown and rendered through the mermaid library. Mermaid is large (~
// 200kB minified for the core + per-diagram chunks), so we load it lazily on
// first render and reuse the same promise across every block.
//
// The renderer uses the dark theme variants to match the surrounding chat UI;
// that includes a slightly larger font that reads right-to-left text better.

type MermaidAPI = {
  initialize: (config: Record<string, unknown>) => void;
  render: (id: string, source: string) => Promise<{ svg: string }>;
};

let mermaidPromise: Promise<MermaidAPI> | null = null;

async function loadMermaid(): Promise<MermaidAPI> {
  if (!mermaidPromise) {
    mermaidPromise = import("mermaid")
      .then((mod) => {
        // The mermaid package exports the default instance on the module
        // namespace; the dynamic-import envelope handles chunk splitting.
        const mermaid =
          (mod as unknown as { default: MermaidAPI }).default ??
          (mod as unknown as MermaidAPI);
        mermaid.initialize({
          startOnLoad: false,
          securityLevel: "strict",
          theme: "dark",
          fontFamily:
            'system-ui, -apple-system, "Segoe UI", Roboto, "Helvetica Neue", Arial, "Noto Sans Arabic", sans-serif',
          flowchart: { useMaxWidth: true, htmlLabels: true, curve: "basis" },
          sequence: { useMaxWidth: true, showSequenceNumbers: false },
        });
        return mermaid;
      })
      .catch((err) => {
        // On import failure, clear the cache so a later render can retry.
        mermaidPromise = null;
        throw err;
      });
  }
  return mermaidPromise;
}

interface RenderOutcome {
  status: "idle" | "loading" | "rendered" | "error";
  svg?: string;
  error?: string;
}

export function useMermaidDiagram(source: string) {
  const { isChunkLoadError } = useMermaidSupport();

  const reloadForChunkLoadError = useChunkReloadGuard();
  const componentId = useId();
  // Stable across re-renders for the lifetime of this mount: each visible
  // block needs its own element id because mermaid.render mutates the
  // document with that id as a scratch target.
  const elementId = useMemo(() => `mermaid-${componentId}`, [componentId]);
  const ref = useRef<HTMLDivElement>(null);
  const [outcome, setOutcome] = useState<RenderOutcome>({ status: "idle" });
  const [visible, setVisible] = useState(false);

  // Only kick off rendering when the block scrolls into view. Mermaid's
  // runtime cost is high enough that lazy-rendering matters on long
  // transcripts with many diagrams.
  useEffect(() => {
    if (!ref.current || typeof IntersectionObserver === "undefined") {
      setVisible(true);
      return;
    }
    const node = ref.current;
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            setVisible(true);
            observer.disconnect();
            return;
          }
        }
      },
      { rootMargin: "200px" },
    );
    observer.observe(node);
    return () => observer.disconnect();
  }, []);

  useEffect(() => {
    if (!visible) return;
    let cancelled = false;
    setOutcome({ status: "loading" });
    loadMermaid()
      .then(async (mermaid) => {
        // mermaid.render mutates the document by inserting a temporary
        // element; we render off-screen and only adopt the resulting SVG
        // string so the host stays declarative.
        const { svg } = await mermaid.render(elementId, source);
        if (cancelled) return;
        setOutcome({ status: "rendered", svg });
      })
      .catch((err: unknown) => {
        if (cancelled) return;
        if (isChunkLoadError(err)) {
          // mermaid.render lazily imports per-diagram chunks after the core
          // loaded, so drop the cached instance as well before retrying.
          mermaidPromise = null;
          if (reloadForChunkLoadError()) return;
        }
        const message = err instanceof Error ? err.message : String(err);
        setOutcome({ status: "error", error: message });
      });
    return () => {
      cancelled = true;
    };
  }, [source, visible, elementId]);

  return { ref, outcome };
}
