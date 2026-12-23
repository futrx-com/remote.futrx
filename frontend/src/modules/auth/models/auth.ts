export interface GoogleOAuthSettings {
  configured: boolean;
  clientId: string;
  redirectUrl: string;
}

/** Which question the local login screen is asking. */
export type LoginMode = "claim" | "login" | "legacy-setup";

export type SignInProvider = "google" | "apple";

/** A sign-in started here and finished in another browser. */
export interface SignInAttempt {
  id: string;
  secret: string;
  /** What the person types in that browser to confirm the attempt. */
  code: string;
}

export interface SignInProgress {
  pending?: boolean;
  authenticated?: boolean;
  twoFactorRequired?: boolean;
}
