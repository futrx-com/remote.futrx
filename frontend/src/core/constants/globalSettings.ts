import type { SettingsTab } from "@/core/models/routes.ts";

/** Global settings tabs in navigation order. */
export const GLOBAL_SETTINGS_TABS: Array<{
  id: SettingsTab;
  label: string;
  description: string;
  /** Titles and controls on the page, so search finds them. Keep in step with it. */
  features: string[];
  icon:
    | "Activity"
    | "Bell"
    | "Bot"
    | "Download"
    | "Info"
    | "Mail"
    | "Monitor"
    | "ShieldCheck"
    | "Server"
    | "Users";
  // Hidden from non-admins instead of showing a notice.
  adminOnly?: boolean;
}> = [
  {
    id: "appearance",
    label: "Appearance",
    description: "Choose how Remote looks on this device.",
    features: ["Theme", "System theme", "Dark mode", "Light mode", "Text size"],
    icon: "Monitor",
  },
  {
    id: "notifications",
    label: "Notifications",
    description: "Get alerted when an agent needs you.",
    features: [
      "Push notifications",
      "Questions waiting on your answer",
      "Finished turns and failed runs",
    ],
    icon: "Bell",
  },
  {
    id: "harnesses",
    label: "Harnesses",
    description: "Configure harness access and authentication.",
    features: [
      "Harness authentication",
      "Provider accounts",
      "API key",
      "Switch account",
      "Sign in and reconnect",
    ],
    icon: "Bot",
  },
  {
    id: "usage",
    label: "Usage",
    description: "Track token usage per project, user, provider, and model.",
    features: [
      "Plan limits",
      "Daily usage",
      "Usage history",
      "Total tokens",
      "Runs",
      "Active projects",
      "Ledger maintenance",
    ],
    icon: "Activity",
    adminOnly: true,
  },
  {
    id: "users",
    label: "Users",
    description: "Control who can access this server.",
    features: [
      "Your name",
      "Google sign-in for users",
      "Add and remove users",
      "Change role",
      "Default role",
    ],
    icon: "Users",
  },
  {
    id: "permissions",
    label: "Permissions",
    description: "Roles, assignments, and bindings.",
    features: [
      "Roles",
      "Role bindings",
      "Assignments",
      "Permission definitions",
    ],
    icon: "ShieldCheck",
  },
  {
    id: "audit",
    label: "Audit log",
    description: "Review who did what on this server.",
    features: ["Activity log", "Filter activity", "Export audit log"],
    icon: "Activity",
  },
  {
    id: "security",
    label: "Security",
    description:
      "Manage two-factor authentication, sessions, and sign-in history.",
    features: [
      "Two-factor authentication (2FA)",
      "Authenticator app",
      "Recovery codes",
      "Alert on depleted recovery codes",
      "Single active session",
      "Sign-in history",
    ],
    icon: "ShieldCheck",
  },
  {
    id: "applications",
    label: "Applications",
    description:
      "Install databases and services that run globally on this server.",
    features: [
      "Installed applications",
      "Application catalog",
      "Marketplace releases",
      "Uploaded applications",
      "Install and uninstall",
      "Host port",
      "Connection details and passwords",
    ],
    icon: "Server",
  },
  {
    id: "updates",
    label: "Updates",
    description: "Check for new releases and install them.",
    features: [
      "Remote version",
      "Application version",
      "App updates",
      "Release notes",
      "Installer log",
    ],
    icon: "Download",
  },
  {
    id: "info",
    label: "Info",
    description: "View details about the main parent server.",
    features: [
      "Server URL",
      "Hostname",
      "Operating system",
      "Kernel",
      "App version",
      "Uptime",
      "CPU usage",
      "Memory usage",
      "Storage usage",
      "Network transfer",
      "Remote process",
    ],
    icon: "Info",
  },
  {
    id: "email",
    label: "Email",
    description: "Send mail from this server through SMTP.",
    features: [
      "Email delivery",
      "SMTP connection",
      "Gmail",
      "SMTP security and authentication",
      "Send test email",
    ],
    icon: "Mail",
  },
];

export const GLOBAL_SETTINGS_GROUPS: Array<{
  label: string;
  sections: SettingsTab[];
}> = [
  {
    label: "Preferences",
    sections: ["appearance", "notifications", "security"],
  },
  {
    label: "Administration",
    sections: ["harnesses", "usage", "users", "permissions", "audit"],
  },
  { label: "Server", sections: ["applications", "email", "updates", "info"] },
];
