import { sendHttpRequest } from "@/core/transport/http/http";
import { requestJson } from "@/core/transport/http/apiRequest";
import type {
  GoogleOAuthSettings,
  SignInAttempt,
  SignInProgress,
  SignInProvider,
} from "@/modules/auth/models/auth.ts";
import type { AuthSession } from "@/modules/auth/models/session.ts";
import { ApiError } from "@/core/errors/apiError.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";
import { UNAUTHENTICATED_SESSION } from "@/modules/auth/constants/auth.ts";

export async function fetchAuthSession(): Promise<AuthSession> {
  try {
    const response = await sendHttpRequest("GET", API_ROUTES.authSession);
    if (!response.ok) return UNAUTHENTICATED_SESSION;
    const data = await response.json();
    return {
      authenticated: !!data.authenticated,
      claimed: !!data.claimed,
      localAdminConfigured: !!data.localAdminConfigured,
      googleOAuthEnabled: !!data.googleOAuthEnabled,
      appleOAuthEnabled: !!data.appleOAuthEnabled,
      googleClientId: data.googleClientId ?? "",
      adminEmail: data.adminEmail ?? "",
      email: data.email ?? "",
      isAdmin: !!data.isAdmin,
      isRegistered: !!data.isRegistered,
    };
  } catch {
    return UNAUTHENTICATED_SESSION;
  }
}

export const localAuthApi = {
  // setupToken is sent in the body, never the query string, so it stays out
  // of reverse-proxy access logs.
  claim: (email: string, password: string, setupToken: string) =>
    requestPreSessionJson<AuthSession>("/auth/local/claim", {
      email,
      password,
      setupToken,
    }),
  login: (email: string, password: string) =>
    requestLocalAuthOrChallenge("/auth/local/login", email, password),
};

// twoFactorApi completes (or cancels) the pending-login challenge issued by
// localAuthApi.login (or the Google callback redirect) when the account has
// 2FA enabled. Pre-session, like localAuthApi, so it talks to sendHttpRequest
// directly rather than requestJson - a wrong code intentionally returns 401
// here and must not trigger requestJson's "session expired, reload" behavior.
export const twoFactorApi = {
  verify: (code: string) =>
    requestPreSessionJson<AuthSession>(API_ROUTES.auth2fa.verify, { code }),
  cancel: async (): Promise<void> => {
    await sendHttpRequest("POST", API_ROUTES.auth2fa.cancel);
  },
};

// browserSignInApi signs in through another browser: it starts an attempt,
// the person finishes it there after typing the code, and polling collects
// the session.
export const browserSignInApi = {
  start: (provider: SignInProvider) =>
    requestPreSessionJson<SignInAttempt>(`/auth/${provider}/start`, undefined),
  poll: (provider: SignInProvider, { id, secret }: SignInAttempt) =>
    requestPreSessionJson<SignInProgress>(`/auth/${provider}/poll`, {
      id,
      secret,
    }),
};

export const googleOAuthApi = {
  get: () => requestJson<GoogleOAuthSettings>("GET", API_ROUTES.googleOAuth),
  save: (clientId: string, clientSecret: string) =>
    requestJson<GoogleOAuthSettings>("PUT", API_ROUTES.googleOAuth, {
      clientId,
      clientSecret,
    }),
};

async function requestPreSessionJson<T>(
  url: string,
  body: unknown,
): Promise<T> {
  const response = await sendHttpRequest("POST", url, body);
  if (!response.ok) {
    let message = `${response.status}`;
    try {
      message = (await response.json()).error || message;
    } catch {}
    throw new ApiError(message, response.status);
  }
  return response.json() as Promise<T>;
}

type LocalLoginResult =
  | { twoFactorRequired: true }
  | { twoFactorRequired: false; session: AuthSession };

type LocalLoginResponse =
  { twoFactorRequired: true } | (AuthSession & { twoFactorRequired?: false });

// Local login's response shape now branches: an account with 2FA enabled
// gets {twoFactorRequired: true} and a pending cookie instead of a full
// AuthSession.
async function requestLocalAuthOrChallenge(
  url: string,
  email: string,
  password: string,
): Promise<LocalLoginResult> {
  const data = await requestPreSessionJson<LocalLoginResponse>(url, {
    email,
    password,
  });
  if (data.twoFactorRequired) return { twoFactorRequired: true };
  return { twoFactorRequired: false, session: data };
}
