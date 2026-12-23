import { useMobileRemote } from "@/core/hooks/useMobileRemote.mobile";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useNativePush } from "@/modules/notifications/hooks/useNativePush.mobile.ts";
import { NotificationSettings } from "@/modules/notifications/ui/mobile/NotificationSettings.tsx";

/** The Notifications settings page. */
export function NotificationsSettingsPage() {
  const { auth } = useAuthContext();
  const { origin } = useMobileRemote();
  const push = useNativePush(origin(), auth.email || auth.adminEmail);
  return <NotificationSettings push={push} />;
}
