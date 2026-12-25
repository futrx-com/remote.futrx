import { type ComponentType } from "react";
import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import { Info, Key, Server, Settings, Users } from "@/core/ui/web/icons.tsx";

/** Project settings tabs in navigation order. */
export const PROJECT_SETTINGS_TABS: Array<{
  id: ProjectSettingsTab;
  label: string;
  description: string;
  /** Titles and controls on the page, so search finds them. */
  features: string[];
  Icon: ComponentType<{ className?: string }>;
}> = [
  {
    id: "info",
    label: "Info",
    description:
      "Inspect the container, operating system, resources, network, and agent tooling.",
    features: [
      "Container state",
      "Operating system",
      "Resources",
      "Memory and CPU",
      "Disk usage",
      "Network",
      "Workspace mount",
      "Resource limits",
      "Agent CLI",
      "Usage this month",
    ],
    Icon: Info,
  },
  {
    id: "general",
    label: "Settings",
    description:
      "Manage this project's container lifecycle and destructive actions.",
    features: [
      "Project name",
      "Rename project",
      "Project lifecycle",
      "Start, stop and restart",
      "Delete project",
    ],
    Icon: Settings,
  },
  {
    id: "secrets",
    label: "Secrets",
    description:
      "Store keys and passwords for agents in this project to read or use.",
    features: [
      "Secrets agents can read",
      "Protected secrets",
      "Environment variables",
      "API keys",
    ],
    Icon: Key,
  },
  {
    id: "applications",
    label: "Applications",
    description:
      "Install databases and other services into this project's container.",
    features: [
      "Installed applications",
      "Application catalog",
      "Databases and services",
    ],
    Icon: Server,
  },
  {
    id: "sharing",
    label: "Sharing",
    description:
      "Control which registered users can access this project, and hand out public preview links.",
    features: ["Project access", "Public preview links"],
    Icon: Users,
  },
];
