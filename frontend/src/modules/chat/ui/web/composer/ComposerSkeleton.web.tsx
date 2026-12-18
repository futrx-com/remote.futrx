import { Skeleton } from "@/core/ui/web/Skeleton.web.tsx";

/** Match the resting textarea and control row without mounting editable controls. */
export function ComposerSkeleton() {
  return (
    <div
      aria-hidden="true"
      className="chat-opening-placeholder mx-auto w-full max-w-[54rem] flex-none"
    >
      <div className="codex-composer-card composer-form mx-3 mb-3 px-3 pt-2.5">
        <div className="h-12 px-1.5 pt-3 max-md:h-[3.25rem]">
          <Skeleton className="h-2.5 w-44 max-w-[64%]" />
        </div>
        <div className="flex items-center gap-4 pt-1.5">
          <Skeleton className="size-6" />
          <Skeleton className="h-2.5 w-28 max-w-[38%]" />
          <Skeleton className="hidden h-2.5 w-16 md:block" />
          <Skeleton className="ms-auto size-9" />
        </div>
      </div>
    </div>
  );
}
