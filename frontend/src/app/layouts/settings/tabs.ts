import type { ComponentType } from "preact";
import type { SettingsTab } from "@/modules/workspace/models/workspace.ts";
import {
  Activity,
  Bell,
  Bot,
  Download,
  Info,
  Mail,
  Monitor,
  ShieldCheck,
  Server,
  Users,
} from "@/ui/icons.tsx";

/** Global settings tabs in navigation order; each has a page in this folder. */
export const GLOBAL_SETTINGS_TABS: Array<{
  id: SettingsTab;
  label: string;
  description: string;
  Icon: ComponentType<{ class?: string }>;
  // Hidden from non-admins instead of showing a notice.
  adminOnly?: boolean;
}> = [
  {
    id: "appearance",
    label: "Appearance",
    description: "Choose how Remote looks on this device.",
    Icon: Monitor,
  },
  {
    id: "notifications",
    label: "Notifications",
    description: "Get alerted when an agent needs you.",
    Icon: Bell,
  },
  {
    id: "harnesses",
    label: "Harnesses",
    description: "Configure harness access and authentication.",
    Icon: Bot,
  },
  {
    id: "usage",
    label: "Usage",
    description: "Track token usage per project, user, provider, and model.",
    Icon: Activity,
    adminOnly: true,
  },
  {
    id: "users",
    label: "Users",
    description: "Control who can access this server.",
    Icon: Users,
  },
  {
    id: "permissions",
    label: "Permissions",
    description: "Roles, assignments, and bindings.",
    Icon: ShieldCheck,
  },
  {
    id: "audit",
    label: "Audit log",
    description: "Review who did what on this server.",
    Icon: Activity,
  },
  {
    id: "security",
    label: "Security",
    description: "Manage two-factor authentication, sessions, and sign-in history.",
    Icon: ShieldCheck,
  },
  {
    id: "applications",
    label: "Applications",
    description: "Install databases and services that run globally on this server.",
    Icon: Server,
  },
  {
    id: "updates",
    label: "Updates",
    description: "Check for new releases and install them.",
    Icon: Download,
  },
  {
    id: "info",
    label: "Info",
    description: "View details about the main parent server.",
    Icon: Info,
  },
  {
    id: "email",
    label: "Email",
    description: "Send mail from this server through SMTP.",
    Icon: Mail,
  },
];
