import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { usePushNotifications } from "@/modules/notifications/hooks/web/usePushNotifications.web.ts";
import { NotificationSettings } from "@/modules/notifications/ui/web/NotificationSettings.web.tsx";

/** `/settings/notifications` */
export function NotificationsSettingsPage() {
  const { auth } = useAuthContext();
  const push = usePushNotifications(true, auth.email || auth.adminEmail);
  return <NotificationSettings push={push} />;
}
