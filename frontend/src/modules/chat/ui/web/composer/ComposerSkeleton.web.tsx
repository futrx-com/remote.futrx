import { Skeleton } from "@/core/ui/web/Skeleton.web.tsx";

/** Match the resting textarea and control row without mounting editable controls. */
export function ComposerSkeleton() {
  return (
    <div
      aria-hidden="true"
      class="chat-opening-placeholder mx-auto w-full max-w-[54rem] flex-none"
    >
      <div class="codex-composer-card composer-form mx-3 mb-3 px-3 pt-2.5">
        <div class="h-12 px-1.5 pt-3 max-md:h-[3.25rem]">
          <Skeleton class="h-2.5 w-44 max-w-[64%]" />
        </div>
        <div class="flex items-center gap-4 pt-1.5">
          <Skeleton class="size-6" />
          <Skeleton class="h-2.5 w-28 max-w-[38%]" />
          <Skeleton class="hidden h-2.5 w-16 md:block" />
          <Skeleton class="ms-auto size-9" />
        </div>
      </div>
    </div>
  );
}
