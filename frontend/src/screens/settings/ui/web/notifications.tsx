import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useDesktop } from "@/core/hooks/useDesktop.web.ts";
import { useDesktopNotifications } from "@/modules/notifications/hooks/useDesktopNotifications.web.ts";
import { usePushNotifications } from "@/modules/notifications/hooks/usePushNotifications.web.ts";
import { NotificationSettings } from "@/modules/notifications/ui/web/NotificationSettings.tsx";

/** `/settings/notifications` */
export function NotificationsSettingsPage() {
  const { auth } = useAuthContext();
  const { isDesktop } = useDesktop();
  // The desktop app has no web push; it shows the server's alerts itself.
  const push = usePushNotifications(!isDesktop, auth.email || auth.adminEmail);
  const desktop = useDesktopNotifications();
  return <NotificationSettings push={isDesktop ? desktop : push} />;
}
