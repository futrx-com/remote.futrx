import { useAuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import { usePushNotifications } from "@/modules/notifications/hooks/usePushNotifications.ts";
import { NotificationSettings } from "@/modules/notifications/ui/NotificationSettings.tsx";

/** `/settings/notifications` */
export function NotificationsSettingsPage() {
  const { auth } = useAuthContext();
  const push = usePushNotifications(true, auth.email || auth.adminEmail);
  return <NotificationSettings push={push} />;
}
