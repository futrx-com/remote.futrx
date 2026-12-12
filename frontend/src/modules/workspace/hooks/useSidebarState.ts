import { useEffect, useState } from "preact/hooks";
import { sidebarPreferenceService } from "@/modules/workspace/state/persistent/sidebarPreferenceService.ts";
import { useDismissShortcut } from "@/core/hooks/useDismissShortcut.ts";

export function useSidebarState(open: boolean, onClose: () => void) {
  const [collapsed, setCollapsed] = useState<Record<string, boolean>>(() =>
    sidebarPreferenceService.readCollapsedProjects(),
  );
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() =>
    sidebarPreferenceService.readCollapsed(),
  );

  const [dismissedNotice, setDismissedNotice] = useState(() =>
    sidebarPreferenceService.readDismissedNotice(),
  );

  useDismissShortcut(onClose, { enabled: open });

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

  function dismissNotice(notice: string) {
    setDismissedNotice(notice);
    sidebarPreferenceService.writeDismissedNotice(notice);
  }

  return {
    dismissedNotice,
    dismissNotice,
    collapsed,
    toggleCollapsed,
    sidebarCollapsed,
    toggleSidebarCollapsed,
  };
}
