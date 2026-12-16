import { Skeleton } from "@/core/ui/web/Skeleton.web.tsx";

// The preview sits outside the scroll container so it cannot change the
// restored reading position, even on a short screen.
export function MessageSkeleton() {
  return (
    <div class="chat-opening-placeholder pointer-events-none absolute inset-0 overflow-hidden px-4 pt-5 sm:px-6 md:px-8 md:pt-8">
      <div class="mx-auto w-full max-w-[48rem]">
        <div
          role="status"
          class="mb-6 flex items-center gap-2 text-sm text-ink-300"
        >
          <span aria-hidden="true" class="size-1.5 rounded-full bg-current" />
          Loading conversation…
        </div>
        <div class="chat-preview space-y-10" aria-hidden="true">
          <div class="space-y-6">
            <Skeleton class="ms-auto h-10 w-[46%] !rounded-[1.25rem]" />
            <div class="space-y-3.5">
              <Skeleton class="h-2.5 w-[94%]" />
              <Skeleton class="h-2.5 w-[80%]" />
              <Skeleton class="h-2.5 w-[53%]" />
            </div>
          </div>
          <div class="space-y-6 opacity-60">
            <Skeleton class="ms-auto h-10 w-[32%] !rounded-[1.25rem]" />
            <div class="space-y-3.5">
              <Skeleton class="h-2.5 w-[88%]" />
              <Skeleton class="h-2.5 w-[63%]" />
            </div>
          </div>
        </div>
      </div>
    </div>
  );
}
