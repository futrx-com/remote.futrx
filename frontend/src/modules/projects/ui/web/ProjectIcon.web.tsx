import { Folder } from "@/core/ui/web/icons.web.tsx";

/** What stands for a project wherever one is named. */
export function ProjectIcon({ class: className = "" }: { class?: string }) {
  return (
    <Folder
      class={`h-[1.125rem] w-[1.125rem] flex-none text-ink-300 ${className}`}
      aria-hidden="true"
    />
  );
}
