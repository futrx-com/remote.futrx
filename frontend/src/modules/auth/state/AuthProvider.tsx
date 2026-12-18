import { type ReactNode } from "react";
import {
  AuthContext,
  type AuthContextValue,
} from "@/modules/auth/state/AuthContext.ts";
import { useEffect, useMemo, useRef } from "react";
import { harnessCapabilityCatalogStore } from "@/core/state/memory/harnessCapabilityCatalogStore.ts";
import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService.ts";
import { useHarnessAuthRegistry } from "@/modules/harnesses/hooks/useHarnessAuthRegistry.ts";
import { useAuth } from "@/modules/auth/hooks/useAuth.ts";

interface ProviderAuthMarker {
  userId: string;
  revision: string;
}

export function AuthProvider({ children }: { children: ReactNode }) {
  ////////////////
  // Local State
  ////////////////
  const auth = useAuth();
  // A valid local-admin or invited-user session may proceed to provider setup.
  const appAuthOk = auth.authenticated && (auth.isRegistered || auth.isAdmin);
  const providerAuthEnabled = appAuthOk && auth.localAdminConfigured;
  const agentAuth = useHarnessAuthRegistry(providerAuthEnabled);
  const providerAuthChecked = agentAuth.checked;
  const providerAuthenticated = agentAuth.gateReady;
  const gateOpen =
    providerAuthEnabled && providerAuthChecked && providerAuthenticated;
  const revision = harnessAuthRegistryService.revision(agentAuth.providers);

  ////////////////
  // Refs
  ////////////////
  const previousProviderAuth = useRef<ProviderAuthMarker | null>(null);

  ////////////////
  // Effects
  ////////////////
  useEffect(() => {
    const userId = auth.email || auth.adminEmail;
    if (!providerAuthChecked || !userId) return;

    const current: ProviderAuthMarker = {
      userId: userId.trim().toLowerCase(),
      revision,
    };
    const previous = previousProviderAuth.current;
    previousProviderAuth.current = current;
    if (
      !previous ||
      previous.userId !== current.userId ||
      previous.revision === current.revision
    ) {
      return;
    }

    // Provider identity and entitlements affect live model discovery. Request
    // a refresh for every capability scope mounted in this browser.
    harnessCapabilityCatalogStore.getState().invalidateUser(current.userId);
  }, [auth.email, auth.adminEmail, providerAuthChecked, revision]);

  ////////////////
  // Context Value
  ////////////////
  // React re-renders every subscriber whenever this value fails an `Object.is`
  // check, and ten call sites read this context — the sidebar and the composer
  // among them. A fresh literal here repainted all of them on every agent-auth
  // websocket push, however unrelated.
  const value = useMemo<AuthContextValue>(
    () => ({
      auth,
      agentAuth,
      appAuthOk,
      providerAuthChecked,
      providerAuthenticated,
      gateOpen,
    }),
    [
      auth,
      agentAuth,
      appAuthOk,
      providerAuthChecked,
      providerAuthenticated,
      gateOpen,
    ],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
