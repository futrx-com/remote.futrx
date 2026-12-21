import { pushSubscriptionService } from "@/modules/notifications/services/pushSubscriptionService.web.ts";

const prepareForLogout = pushSubscriptionService.prepareForLogout.bind(
  pushSubscriptionService,
);

export function usePreparePushLogout() {
  return prepareForLogout;
}
