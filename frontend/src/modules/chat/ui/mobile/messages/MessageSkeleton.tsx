import { Skeleton } from "@/core/ui/mobile/Skeleton.tsx";
import { Div, Span } from "@/core/ui/mobile/Dom";

// The preview sits outside the scroll container so it cannot change the
// restored reading position, even on a short screen.
export function MessageSkeleton() {
  return (
    <Div className="chat-opening-placeholder absolute inset-0 overflow-hidden px-4 pt-5">
      <Div className="mx-auto w-full max-w-[48rem]">
        <Div
          accessibilityRole="summary"
          className="mb-6 flex items-center gap-2 text-sm text-ink-300"
        >
          <Span className="size-1.5 rounded-full bg-current" />
          Loading conversation…
        </Div>
        <Div className="chat-preview space-y-10">
          <Div className="space-y-6">
            <Skeleton className="ms-auto h-10 w-[46%] !rounded-[1.25rem]" />
            <Div className="space-y-3.5">
              <Skeleton className="h-2.5 w-[94%]" />
              <Skeleton className="h-2.5 w-[80%]" />
              <Skeleton className="h-2.5 w-[53%]" />
            </Div>
          </Div>
          <Div className="space-y-6 opacity-60">
            <Skeleton className="ms-auto h-10 w-[32%] !rounded-[1.25rem]" />
            <Div className="space-y-3.5">
              <Skeleton className="h-2.5 w-[88%]" />
              <Skeleton className="h-2.5 w-[63%]" />
            </Div>
          </Div>
        </Div>
      </Div>
    </Div>
  );
}
