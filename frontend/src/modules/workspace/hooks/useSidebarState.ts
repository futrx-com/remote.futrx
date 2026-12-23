import { useEffect, useState } from "react";
import type { ChatMeta } from "@/modules/chat/models/chat.ts";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import { sidebarPreferenceService } from "@/modules/workspace/state/sidebarPreferenceService.ts";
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

  const [dismissedNotices, setDismissedNotices] = useState(() =>
    sidebarPreferenceService.readDismissedNotices(),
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
    setCollapsed((current) => ({ ...current, [id]: !current[id] }));
  }

  function toggleSidebarCollapsed() {
    setSidebarCollapsed((current) => !current);
  }

  function dismissNotice(kind: "core" | "apps", version: string) {
    setDismissedNotices((current) => ({ ...current, [kind]: version }));
    sidebarPreferenceService.writeDismissedNotice(kind, version);
  }

  return {
    dismissedNotices,
    dismissNotice,
    collapsed,
    toggleCollapsed,
    sidebarCollapsed,
    toggleSidebarCollapsed,
  };
}
