import type { ComponentType, ReactNode } from "react";
import type { WorkspaceState } from "@/modules/workspace/hooks/useMobileWorkspace";
import type { ProjectSettingsSource } from "@/modules/projects/hooks/useProjectSettingsState";
import type { ProjectMeta } from "@/modules/projects/models/project";
import type { UserSettingsContextValue } from "@/modules/settings/models/userSettingsContext.ts";

/** What the mobile Workspace renders but may not import: the router supplies these. */
export interface WorkspaceSlots {
  Providers: ComponentType<{
    children: ReactNode;
    session: { email: string; isAdmin: boolean } | undefined;
    userSettings: UserSettingsContextValue;
  }>;
  GlobalSettings: ComponentType<{
    id: string;
    state: WorkspaceState;
    change: (name: string) => void;
  }>;
  ProjectSettings: ComponentType<{
    source: ProjectSettingsSource;
    onBack: () => void;
    onApplicationsSettled: () => void;
  }>;
  CreateProject: ComponentType<{
    open: boolean;
    projects: ProjectMeta[];
    onClose: () => void;
    onCreate: (name: string) => Promise<void>;
  }>;
}

/** What the mobile auth screen renders but may not import. */
export interface AuthSlots {
  Welcome: ComponentType<{ onFinish: () => void }>;
  Connect: ComponentType<{
    address: string;
    onChangeAddress: (address: string) => void;
    onConnect: () => void;
    connecting: boolean;
    error: string;
  }>;
  workspace: WorkspaceSlots;
}
