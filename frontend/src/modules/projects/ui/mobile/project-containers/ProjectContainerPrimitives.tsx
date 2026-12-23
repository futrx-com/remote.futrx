import { Div, Span } from "@/core/ui/mobile/Dom";

export function Loading({ text }: { text: string }) {
  return (
    <Div className="rounded-md border border-line bg-tint px-3 py-4">
      <Span className="text-center text-[12.5px] text-ink-300">{text}</Span>
    </Div>
  );
}
