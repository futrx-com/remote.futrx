import { useAuthContext } from "@/modules/auth/context/AuthContext.tsx";
import { EmailSettings } from "@/modules/email/components/EmailSettings.tsx";
import { SettingsNotice } from "@/ui/SettingsNotice.tsx";

/** `/settings/email` */
export function EmailSettingsPage() {
  const { auth } = useAuthContext();
  if (!auth.isAdmin) {
    return <SettingsNotice>Email delivery is managed by server administrators.</SettingsNotice>;
  }
  return <EmailSettings defaultRecipient={auth.email} />;
}
