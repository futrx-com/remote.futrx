import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { EmailSettings } from "@/modules/email/ui/web/EmailSettings.web.tsx";
import { SettingsNotice } from "@/core/ui/web/SettingsNotice.web.tsx";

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
