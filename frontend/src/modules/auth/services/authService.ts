import type { TwoFactorService } from "@/modules/auth/models/twoFactor.ts";
import {
  fetchAuthSession as transportFetchAuthSession,
  browserSignInApi,
  googleOAuthApi,
  localAuthApi,
  twoFactorApi,
} from "@/modules/auth/transport/authApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const localAuthService = {
  claim: localAuthApi.claim.bind(localAuthApi),
  login: localAuthApi.login.bind(localAuthApi),
};

export const twoFactorService: TwoFactorService = {
  cancel: () => twoFactorApi.cancel(),
  verify: async (code) => {
    await twoFactorApi.verify(code);
  },
};

export const browserSignInService = {
  start: browserSignInApi.start.bind(browserSignInApi),
  poll: browserSignInApi.poll.bind(browserSignInApi),
};

export const googleOAuthService = {
  get: googleOAuthApi.get.bind(googleOAuthApi),
  save: googleOAuthApi.save.bind(googleOAuthApi),
};

export const fetchAuthSession: typeof transportFetchAuthSession = (...args) =>
  transportFetchAuthSession(...args);
