import { pushSubscriptionApi } from "@/modules/notifications/transport/web/pushSubscriptionApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const pushSubscriptionService = {
  blocker: pushSubscriptionApi.blocker.bind(pushSubscriptionApi),
  disable: pushSubscriptionApi.disable.bind(pushSubscriptionApi),
  enable: pushSubscriptionApi.enable.bind(pushSubscriptionApi),
  ensureRegistered:
    pushSubscriptionApi.ensureRegistered.bind(pushSubscriptionApi),
  prepareForLogout:
    pushSubscriptionApi.prepareForLogout.bind(pushSubscriptionApi),
};
