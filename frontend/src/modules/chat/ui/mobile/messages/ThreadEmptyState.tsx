import { Div, Span } from "@/core/ui/mobile/Dom";
export function ThreadEmptyState() {
  return (
    <Div className="mx-auto w-full max-w-[48rem] px-5 pb-5 text-center">
      <Span className="text-balance font-serif text-[32px] leading-tight tracking-[-0.035em] text-ink-50">
        What’s on your mind?
      </Span>
      <Span className="mx-auto max-w-[29rem] mt-2 text-balance text-sm leading-relaxed text-ink-300">
        Your work can keep running on your server after you close this tab.
      </Span>
    </Div>
  );
}
