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
} from "@/core/ui/web/icons.web.tsx";

import { GLOBAL_SETTINGS_TABS as tabs } from "@/core/constants/globalSettings.ts";

const icons = {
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
};
export const GLOBAL_SETTINGS_TABS = tabs.map(({ icon, ...tab }) => ({
  ...tab,
  Icon: icons[icon],
}));
