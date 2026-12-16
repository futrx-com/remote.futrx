import { useEffect, useState } from "preact/hooks";
import { sidebarPreferenceService } from "@/modules/workspace/state/persistent/web/sidebarPreferenceService.web.ts";
import { useDismissShortcut } from "@/core/hooks/web/useDismissShortcut.web.ts";

export function useSidebarState(open: boolean, onClose: () => void) {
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
