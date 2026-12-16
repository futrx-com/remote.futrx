import { useSecuritySettings } from "@/modules/auth/hooks/web/useSecuritySettings.web.ts";
import { SecuritySettings } from "@/modules/auth/ui/web/security/SecuritySettings.web.tsx";

/** `/settings/security` */
export function SecuritySettingsPage() {
  const security = useSecuritySettings(true);
  return <SecuritySettings controller={security} />;
}
