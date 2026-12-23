import { useMemo, type ReactNode } from "react";
import { UNAUTHENTICATED_SESSION } from "@/modules/auth/constants/auth.ts";
import { useHarnessAuthRegistry } from "@/modules/harnesses/hooks/useHarnessAuthRegistry.ts";
import {
  AuthContext,
  type AuthContextValue,
} from "@/modules/auth/state/AuthContext.ts";

/**
 * Fills the context web screens read with the signed-in session the workspace
 * already holds, so a screen calls `useAuthContext()` on both platforms. The
 * phone signs in before the workspace opens, so the gate is open here.
 */
export function SessionAuthProvider({
  session,
  children,
}: {
  session: { email: string; isAdmin: boolean } | undefined;
  children: ReactNode;
}) {
  const agentAuth = useHarnessAuthRegistry(session?.isAdmin === true);
  const value = useMemo<AuthContextValue>(
    () => ({
      auth: {
        ...UNAUTHENTICATED_SESSION,
        authenticated: session !== undefined,
        claimed: session !== undefined,
        localAdminConfigured: session !== undefined,
        email: session?.email ?? "",
        isAdmin: session?.isAdmin === true,
        isRegistered: session !== undefined,
        loading: session === undefined,
        refresh: async () => {},
      },
      agentAuth,
      appAuthOk: session !== undefined,
      providerAuthChecked: agentAuth.checked,
      providerAuthenticated: agentAuth.gateReady,
      gateOpen: session !== undefined,
    }),
    [session, agentAuth],
  );
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
