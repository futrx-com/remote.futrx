import { harnessAuthApi } from "@/modules/harnesses/transport/harnessAuthApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const harnessAuthService = {
  activateAccount: harnessAuthApi.activateAccount.bind(harnessAuthApi),
  cancelCodeLogin: harnessAuthApi.cancelCodeLogin.bind(harnessAuthApi),
  deleteAPIKey: harnessAuthApi.deleteAPIKey.bind(harnessAuthApi),
  deleteAccount: harnessAuthApi.deleteAccount.bind(harnessAuthApi),
  fetchCatalog: harnessAuthApi.fetchCatalog.bind(harnessAuthApi),
  importAccount: harnessAuthApi.importAccount.bind(harnessAuthApi),
  saveAPIKey: harnessAuthApi.saveAPIKey.bind(harnessAuthApi),
  startAccountLogin: harnessAuthApi.startAccountLogin.bind(harnessAuthApi),
  startCodeLogin: harnessAuthApi.startCodeLogin.bind(harnessAuthApi),
  startDeviceLogin: harnessAuthApi.startDeviceLogin.bind(harnessAuthApi),
  submitCode: harnessAuthApi.submitCode.bind(harnessAuthApi),
  submitPlan: harnessAuthApi.submitPlan.bind(harnessAuthApi),
  subscribe: harnessAuthApi.subscribe.bind(harnessAuthApi),
};
