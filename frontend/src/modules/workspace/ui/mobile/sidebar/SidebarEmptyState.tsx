import { Button, Div } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions";

export function SidebarEmptyState({
  onNewProject,
}: {
  onNewProject: () => void;
}) {
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  return (
    <Div className="mx-1 items-center rounded-card border border-dashed border-line-strong px-4 py-8">
      <Ico name="Folder" className="mb-3 h-7 w-7 text-ink-400" />
      <Div className="text-[13px] font-medium text-ink-100">
        No projects yet
      </Div>
      <Div className="mt-1.5 text-center text-[12px] leading-relaxed text-ink-400">
        Keep chats and files together for each goal, client, or idea.
      </Div>
      {canCreateProject && (
        <Button
          onClick={onNewProject}
          className="mt-4 flex h-8 items-center gap-1.5 rounded-control bg-tint-strong px-3 text-[13px] font-medium text-ink-100"
        >
          <Ico name="Plus" className="h-4 w-4" /> New project
        </Button>
      )}
    </Div>
  );
}

export function SidebarNoMatches() {
  return (
    <Div className="mx-1 items-center rounded-card border border-dashed border-line-strong px-4 py-6">
      <Ico name="Search" className="mb-2 h-5 w-5 text-ink-400" />
      <Div className="text-[13px] text-ink-400">No matches</Div>
    </Div>
  );
}
