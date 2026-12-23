import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { EmailSettings } from "@/modules/email/ui/mobile/EmailSettings.tsx";
import { SettingsNotice } from "@/core/ui/mobile/SettingsNotice.tsx";

/** The Email settings page. */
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
