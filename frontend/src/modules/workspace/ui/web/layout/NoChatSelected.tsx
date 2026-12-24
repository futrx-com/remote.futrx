import { useEffectivePermissions } from "@/modules/permissions/hooks/useEffectivePermissions.ts";
import { Folder, Menu, Plus } from "@/core/ui/web/icons.tsx";

export function NoChatSelected({
  hasProjects,
  onNewProject,
  onNewChat,
  onHamburger,
}: {
  hasProjects: boolean;
  onNewProject: () => void;
  onNewChat: () => void;
  onHamburger: () => void;
}) {
  const permissions = useEffectivePermissions();
  const canCreateProject = permissions["projects.project.create"] === true;
  return (
    <div className="flex-1 flex flex-col min-h-0">
      <header
        data-tauri-drag-region="deep"
        className="codex-header top-chrome mobile-fixed-header z-20 flex min-h-[3.25rem] flex-none items-center gap-2 border-b border-line px-2.5 pb-2"
      >
        <button
          type="button"
          onClick={onHamburger}
          className="md:hidden h-10 w-10 text-ink-100 rounded-md hover:bg-tint-strong grid place-items-center"
          aria-label="Toggle sidebar"
        >
          <Menu className="w-5 h-5" />
        </button>
        <span className="text-sm text-ink-200">Remote</span>
      </header>
      <div className="flex-1 overflow-y-auto grid place-items-center text-center p-5">
        <div className="space-y-5 max-w-sm">
          <img src="/brand-mark.png" alt="" className="mx-auto size-10" />
          <div className="text-ink-200">
            <div className="font-semibold text-[24px] tracking-[-0.02em] text-ink-50">
              {hasProjects
                ? "Choose a chat or start fresh"
                : "Create your first project"}
            </div>
            <div className="text-sm mt-2 leading-relaxed text-ink-300">
              {hasProjects
                ? "Open a project in the sidebar to start a chat with its files, or start a loose chat outside a project."
                : "A project keeps related chats and files together in a separate space on your server. Choose a model and let it work, even after you close this tab."}
            </div>
          </div>
          <div className="flex gap-2 justify-center">
            {canCreateProject && (
              <button
                type="button"
                onClick={onNewProject}
                className="btn btn-primary btn-lg"
              >
                <Folder className="w-4 h-4" /> New project
              </button>
            )}
            {hasProjects && permissions["chats.host.create"] && (
              <button
                type="button"
                onClick={onNewChat}
                className="btn btn-secondary btn-lg"
              >
                <Plus className="w-4 h-4" /> Loose chat
              </button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
