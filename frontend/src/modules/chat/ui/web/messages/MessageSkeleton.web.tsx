import { Skeleton } from "@/core/ui/web/Skeleton.web.tsx";

// The preview sits outside the scroll container so it cannot change the
// restored reading position, even on a short screen.
export function MessageSkeleton() {
  return (
    <div className="chat-opening-placeholder pointer-events-none absolute inset-0 overflow-hidden px-4 pt-5 sm:px-6 md:px-8 md:pt-8">
      <div className="mx-auto w-full max-w-[48rem]">
        <div
          role="status"
          className="mb-6 flex items-center gap-2 text-sm text-ink-300"
        >
          <span
            aria-hidden="true"
            className="size-1.5 rounded-full bg-current"
          />
          Loading conversation…
        </div>
        <div className="chat-preview space-y-10" aria-hidden="true">
          <div className="space-y-6">
            <Skeleton className="ms-auto h-10 w-[46%] !rounded-[1.25rem]" />
            <div className="space-y-3.5">
              <Skeleton className="h-2.5 w-[94%]" />
              <Skeleton className="h-2.5 w-[80%]" />
              <Skeleton className="h-2.5 w-[53%]" />
            </div>
          </div>
          <div className="space-y-6 opacity-60">
            <Skeleton className="ms-auto h-10 w-[32%] !rounded-[1.25rem]" />
            <div className="space-y-3.5">
              <Skeleton className="h-2.5 w-[88%]" />
              <Skeleton className="h-2.5 w-[63%]" />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
