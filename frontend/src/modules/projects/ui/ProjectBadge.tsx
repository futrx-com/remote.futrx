import { useWorkspaceChatGroups } from "@/modules/workspace/hooks/useWorkspaceChatGroups.ts";

export function ProjectBadge({
  id,
  name,
  class: className = "",
}: {
  id: string;
  name: string;
  class?: string;
}) {
  const { workspaceNavigationService } = useWorkspaceChatGroups();
  return (
    <span
      class={`project-badge ${className}`}
      style={{ "--badge-hue": workspaceNavigationService.hue(id) }}
      aria-hidden="true"
    >
      {workspaceNavigationService.monogram(name)}
    </span>
  );
}
