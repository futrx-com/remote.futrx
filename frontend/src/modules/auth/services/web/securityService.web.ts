import { securityApi } from "@/modules/auth/transport/http/web/securityApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const securityService = {
  acknowledgeAlert: securityApi.acknowledgeAlert.bind(securityApi),
  beginTwoFactorEnrollment:
    securityApi.beginTwoFactorEnrollment.bind(securityApi),
  confirmTwoFactorEnrollment:
    securityApi.confirmTwoFactorEnrollment.bind(securityApi),
  disableTwoFactor: securityApi.disableTwoFactor.bind(securityApi),
  changePassword: securityApi.changePassword.bind(securityApi),
  fetchSettings: securityApi.fetchSettings.bind(securityApi),
  regenerateRecoveryCodes:
    securityApi.regenerateRecoveryCodes.bind(securityApi),
  updatePreferences: securityApi.updatePreferences.bind(securityApi),
};
