import { createContext } from "preact";
import type { HarnessAuthRegistryState } from "@/core/models/auth.ts";
import type { AuthState } from "@/modules/auth/models/session.ts";

export interface AuthContextValue {
  auth: AuthState;
  agentAuth: HarnessAuthRegistryState;
  appAuthOk: boolean;
  providerAuthChecked: boolean;
  providerAuthenticated: boolean;
  gateOpen: boolean;
}

export const AuthContext = createContext<AuthContextValue | null>(null);
