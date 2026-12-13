import {
  fetchAuthSession as transportFetchAuthSession,
  initialPasswordApi,
  googleOAuthApi,
  localAuthApi,
  twoFactorApi,
} from "@/modules/auth/transport/http/authApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const localAuthService = {
  claim: localAuthApi.claim.bind(localAuthApi),
  login: localAuthApi.login.bind(localAuthApi),
};

export const twoFactorService = {
  cancel: twoFactorApi.cancel.bind(twoFactorApi),
  verify: twoFactorApi.verify.bind(twoFactorApi),
};

export const googleOAuthService = {
  get: googleOAuthApi.get.bind(googleOAuthApi),
  save: googleOAuthApi.save.bind(googleOAuthApi),
};

export const fetchAuthSession: typeof transportFetchAuthSession = (...args) =>
  transportFetchAuthSession(...args);

export const initialPasswordService = initialPasswordApi;
