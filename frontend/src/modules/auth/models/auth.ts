import type { AuthSession } from "@/modules/auth/models/session.ts";
export interface GoogleOAuthSettings {
  configured: boolean;
  clientId: string;
  redirectUrl: string;
}

/** Which question the local login screen is asking. */
export type LoginMode = "claim" | "login" | "legacy-setup";

export type InitialPasswordResult =
  { outcome: "session"; session: AuthSession } | { outcome: "two-factor" };
export type LocalLoginResult =
  InitialPasswordResult | { outcome: "password-change" };
