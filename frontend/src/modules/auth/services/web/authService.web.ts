import type { TwoFactorService } from "@/modules/auth/models/twoFactor.ts";
import {
  fetchAuthSession as transportFetchAuthSession,
  googleOAuthApi,
  localAuthApi,
  twoFactorApi,
} from "@/modules/auth/transport/http/web/authApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const localAuthService = {
  claim: localAuthApi.claim.bind(localAuthApi),
  login: localAuthApi.login.bind(localAuthApi),
};

// The web app is served by the Remote server itself, so there is no origin to
// pick. The mobile counterpart of this factory needs one.
export function createTwoFactorService(_origin?: string): TwoFactorService {
  return {
    cancel: () => twoFactorApi.cancel(),
    verify: async (code) => {
      await twoFactorApi.verify(code);
    },
  };
}

export const googleOAuthService = {
  get: googleOAuthApi.get.bind(googleOAuthApi),
  save: googleOAuthApi.save.bind(googleOAuthApi),
};

export const fetchAuthSession: typeof transportFetchAuthSession = (...args) =>
  transportFetchAuthSession(...args);
