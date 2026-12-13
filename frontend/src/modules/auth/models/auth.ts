export interface GoogleOAuthSettings {
  configured: boolean;
  clientId: string;
  redirectUrl: string;
}

/** Which question the local login screen is asking. */
export type LoginMode = "claim" | "login" | "legacy-setup";
