import { workspaceNavigationService } from "../../services/workspace/workspaceNavigationService.ts";

export function ProjectBadge({ id, name, class: className = "" }: { id: string; name: string; class?: string }) {
  return (
    <span class={`project-badge ${className}`} style={{ "--badge-hue": workspaceNavigationService.hue(id) }} aria-hidden="true">
      {workspaceNavigationService.monogram(name)}
    </span>
  );
}
