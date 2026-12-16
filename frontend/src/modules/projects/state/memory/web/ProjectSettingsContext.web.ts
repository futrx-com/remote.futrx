import { createContext } from "preact";
import type { ProjectMeta } from "@/modules/projects/models/project.ts";
import type { ProjectContainersController } from "@/modules/projects/hooks/web/useProjectContainersController.web.ts";
import type { SecretDraft } from "@/modules/projects/ui/web/project-containers/ProjectSecretsSection.web.tsx";

/** What every project settings page shares, owned by the layout. */
export interface ProjectSettingsContextValue {
  project: ProjectMeta;
  controller: ProjectContainersController;
  /** The unsaved "add secret" form; kept here so it survives tab switches. */
  secretDraft: SecretDraft;
  setSecretDraft: (patch: Partial<SecretDraft>) => void;
  renameProject: (name: string) => Promise<void>;
  deleteProject: () => Promise<void>;
}

export const ProjectSettingsContext =
  createContext<ProjectSettingsContextValue | null>(null);
