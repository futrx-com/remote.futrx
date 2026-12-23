import { useSecuritySettings } from "@/modules/auth/hooks/useSecuritySettings.ts";
import { SecuritySettings } from "@/modules/auth/ui/mobile/security/SecuritySettings.tsx";

/** The Security settings page. */
export function SecuritySettingsPage() {
  const security = useSecuritySettings(true);
  return <SecuritySettings controller={security} />;
}
