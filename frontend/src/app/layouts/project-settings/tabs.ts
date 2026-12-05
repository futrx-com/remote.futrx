import type { ComponentType } from "preact";
import type { ProjectSettingsTab } from "@/modules/workspace/models/workspace.ts";
import { Info, Key, Server, Settings, Users } from "@/ui/icons.tsx";

/** Project settings tabs in navigation order; each has a page in this folder. */
export const PROJECT_SETTINGS_TABS: Array<{
  id: ProjectSettingsTab;
  label: string;
  description: string;
  Icon: ComponentType<{ class?: string }>;
}> = [
  {
    id: "info",
    label: "Info",
    description: "Inspect the container, operating system, resources, network, and agent tooling.",
    Icon: Info,
  },
  {
    id: "general",
    label: "Settings",
    description: "Manage this project's container lifecycle and destructive actions.",
    Icon: Settings,
  },
  {
    id: "secrets",
    label: "Secrets",
    description: "Configure environment secrets passed to agents in this project.",
    Icon: Key,
  },
  {
    id: "applications",
    label: "Applications",
    description: "Install databases and other services into this project's container.",
    Icon: Server,
  },
  {
    id: "sharing",
    label: "Sharing",
    description:
      "Control which registered users can access this project, and hand out public preview links.",
    Icon: Users,
  },
];
