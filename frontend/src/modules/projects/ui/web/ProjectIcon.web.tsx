import { Folder } from "@/core/ui/web/icons.web.tsx";

/** What stands for a project wherever one is named. */
export function ProjectIcon({ className = "" }: { className?: string }) {
  return (
    <Folder
      className={`h-[1.125rem] w-[1.125rem] flex-none text-ink-300 ${className}`}
      aria-hidden="true"
    />
  );
}
