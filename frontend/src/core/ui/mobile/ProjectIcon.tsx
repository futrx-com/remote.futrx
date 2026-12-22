import { Ico } from "@/core/ui/mobile/Ico";

/** What stands for a project wherever one is named. */
export function ProjectIcon({ className = "" }: { className?: string }) {
  return (
    <Ico
      name="Folder"
      className={`h-[1.125rem] w-[1.125rem] flex-none text-ink-300 ${className}`}
    />
  );
}
