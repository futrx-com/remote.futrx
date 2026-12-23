import { Span } from "@/core/ui/mobile/Dom";
export function CodeBlock({ text, lang }: { text: string; lang?: string }) {
  return (
    <Span
      className={`overflow-x-auto p-3 text-[12.5px] leading-relaxed font-mono text-ink-100 ${lang === "diff" ? "" : ""}`}
    >
      {text}
    </Span>
  );
}
