import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { Folder, Plus, Search } from "@/core/ui/web/icons.web.tsx";

export function SidebarEmptyState({
  onNewProject,
}: {
  onNewProject: () => void;
}) {
  const canCreateProject =
    useEffectivePermissions()["projects.project.create"] === true;
  return (
    <div className="mx-1 rounded-card border border-dashed border-line-strong px-4 py-8 text-center text-sm text-ink-300">
      <Folder className="mx-auto mb-3 h-7 w-7 text-ink-400" />
      <div className="text-[13px] font-medium text-ink-100">
        No projects yet
      </div>
      <div className="mt-1.5 text-[12px] leading-relaxed text-ink-400">
        Keep chats and files together for each goal, client, or idea.
      </div>
      {canCreateProject && (
        <button
          type="button"
          onClick={onNewProject}
          className="mt-4 inline-flex h-8 items-center gap-1.5 rounded-control bg-tint-strong px-3 text-[13px] font-medium text-ink-100 transition-colors hover:bg-tint-active"
        >
          <Plus className="w-4 h-4" /> New project
        </button>
      )}
    </div>
  );
}

export function SidebarNoMatches() {
  return (
    <div className="mx-1 rounded-card border border-dashed border-line-strong px-4 py-6 text-center text-[13px] text-ink-400">
      <Search className="mx-auto mb-2 h-5 w-5" />
      No matches
    </div>
  );
}
