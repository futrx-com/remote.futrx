import type { ProjectSettingsTab } from "@/core/models/routes.ts";
import type { SettingsShellItem } from "@/core/ui/mobile/SettingsShell.tsx";

/** Project settings tabs in navigation order. */
export const PROJECT_SETTINGS_TABS: SettingsShellItem<ProjectSettingsTab>[] = [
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
    icon: "Info",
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
    icon: "Settings",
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
    icon: "Key",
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
    icon: "Server",
  },
  {
    id: "sharing",
    label: "Sharing",
    description:
      "Control which registered users can access this project, and hand out public preview links.",
    features: ["Project access", "Public preview links"],
    icon: "Users",
  },
];
