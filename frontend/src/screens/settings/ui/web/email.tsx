import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { EmailSettings } from "@/modules/email/ui/web/EmailSettings.tsx";
import { SettingsNotice } from "@/core/ui/web/SettingsNotice.tsx";

/** `/settings/email` */
export function EmailSettingsPage() {
  const { auth } = useAuthContext();
  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        Email delivery is managed by server administrators.
      </SettingsNotice>
    );
  }
  return <EmailSettings defaultRecipient={auth.email} />;
}
