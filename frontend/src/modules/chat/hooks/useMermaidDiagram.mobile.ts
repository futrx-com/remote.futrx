import { useEffect, useId, useState } from "react";
import { Platform } from "react-native";
import { useMermaidSupport } from "@/modules/chat/hooks/useMermaidSupport.ts";

// Mermaid draws into a DOM node, so it runs where there is one: the browser
// build and the installed web app. Native has no DOM, and its bundle leaves
// mermaid out (see metro.config.js), so a native diagram stays its source.

type MermaidAPI = {
  initialize: (config: Record<string, unknown>) => void;
  render: (id: string, source: string) => Promise<{ svg: string }>;
};

let mermaidPromise: Promise<MermaidAPI> | null = null;

function loadMermaid(): Promise<MermaidAPI> {
  if (!mermaidPromise) {
    mermaidPromise = import("mermaid")
      .then((mod) => {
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
      .catch((error) => {
        mermaidPromise = null;
        throw error;
      });
  }
  return mermaidPromise;
}

export interface MermaidOutcome {
  status: "unsupported" | "loading" | "rendered" | "error";
  svg?: string;
  error?: string;
}

export function useMermaidDiagram(source: string): MermaidOutcome {
  const { isChunkLoadError } = useMermaidSupport();
  const componentId = useId();
  const elementId = `mermaid-${componentId.replace(/[^\w-]/g, "")}`;
  const [outcome, setOutcome] = useState<MermaidOutcome>({
    status: Platform.OS === "web" ? "loading" : "unsupported",
  });

  useEffect(() => {
    if (Platform.OS !== "web") return;
    let cancelled = false;
    setOutcome({ status: "loading" });
    loadMermaid()
      .then((mermaid) => mermaid.render(elementId, source))
      .then(({ svg }) => {
        if (!cancelled) setOutcome({ status: "rendered", svg });
      })
      .catch((error: unknown) => {
        if (cancelled) return;
        if (isChunkLoadError(error)) mermaidPromise = null;
        setOutcome({
          status: "error",
          error: error instanceof Error ? error.message : String(error),
        });
      });
    return () => {
      cancelled = true;
    };
  }, [source, elementId, isChunkLoadError]);

  return outcome;
}
