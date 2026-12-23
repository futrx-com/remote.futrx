import type { AppUIExtension } from "@/modules/applications/models/application";

const destinations = [
  { id: "project-browser", label: "Browser", icon: "Globe" },
  { id: "file-manager", label: "Workspace files", icon: "Folder" },
  { id: "terminal", label: "Container terminal", icon: "TerminalIcon" },
] as const;

export function useNativeSurfaces(apps: AppUIExtension[], projectId?: string) {
  if (!projectId) return [];
  return destinations.filter(({ id }) =>
    apps.some(({ application }) => application.id === id),
  );
}
