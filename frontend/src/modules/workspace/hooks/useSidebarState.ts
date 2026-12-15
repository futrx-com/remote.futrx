import { useEffect, useState } from "preact/hooks";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { sidebarPreferenceService } from "@/modules/workspace/state/persistent/sidebarPreferenceService.ts";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";

export function useSidebarState(
  open: boolean,
  onClose: () => void,
  projects: ProjectMeta[],
  chats: ChatMeta[],
) {
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>(() =>
    sidebarPreferenceService.readCollapsedProjects(),
  );
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() =>
    sidebarPreferenceService.readCollapsed(),
  );

  useDismissShortcut(onClose, { enabled: open });

  useEffect(() => {
    // Nothing to seed before projects load, and pruning against an empty list
    // would drop what the last session remembered.
    if (projects.length === 0) return;
    setCollapsed((current) => {
      const next = sidebarPreferenceService.seedCollapsedProjects(
        projects,
        chats,
        current,
      );
      return sidebarPreferenceService.hasSameCollapsedProjects(current, next)
        ? current
        : next;
    });
  }, [projects, chats]);

  useEffect(() => {
    sidebarPreferenceService.writeCollapsedProjects(collapsed);
  }, [collapsed]);

  useEffect(() => {
    sidebarPreferenceService.writeCollapsed(sidebarCollapsed);
  }, [sidebarCollapsed]);

  function toggleCollapsed(id: string) {
    const next = !collapsed[id];
    sidebarPreferenceService.setProjectCollapsed(id, next);
    setCollapsed((current) => ({ ...current, [id]: next }));
  }

  function toggleSidebarCollapsed() {
    setSidebarCollapsed((current) => !current);
  }

  return {
    collapsed,
    toggleCollapsed,
    sidebarCollapsed,
    toggleSidebarCollapsed,
  };
}
