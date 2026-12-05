import { useSecuritySettings } from "@/modules/auth/hooks/useSecuritySettings.ts";
import { SecuritySettings } from "@/modules/auth/components/security/SecuritySettings.tsx";

/** `/settings/security` */
export function SecuritySettingsPage() {
  const security = useSecuritySettings(true);
  return <SecuritySettings controller={security} />;
}
