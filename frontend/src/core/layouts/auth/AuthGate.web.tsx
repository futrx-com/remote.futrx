import { type ReactNode, type ComponentType } from "react";
import { useEffect, useState } from "react";
import { LoginScreen } from "@/modules/auth/ui/web/LoginScreen.tsx";
import { AdminSetupWaiting } from "@/modules/auth/ui/web/AdminSetupWaiting.tsx";
import { ProviderAuthWaiting } from "@/modules/auth/ui/web/ProviderAuthWaiting.tsx";
import { ProviderLoginScreen } from "@/core/layouts/auth/ProviderLoginScreen.web.tsx";
import { LoadingScreen } from "@/core/ui/web/LoadingScreen.tsx";
import { WorkspaceSkeleton } from "@/core/layouts/workspace/WorkspaceSkeleton.web.tsx";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useAdminSetupPolling } from "@/modules/auth/hooks/useAdminSetupPolling.ts";
import { useWorkspaceBootHint } from "@/modules/workspace/hooks/useWorkspaceBootHint.ts";

type WorkspaceRouteComponent = ComponentType<{
  enabled: boolean;
  children: ReactNode;
}>;

/**
 * Shows sign-in and setup screens until the workspace may open, then mounts
 * the lazy workspace shell around `children` (the page router). `preload`
 * fetches the page chunks alongside the shell so the first page paints
 * without a blank frame.
 */
export function AuthGate({
  children,
  preload,
}: {
  children: ReactNode;
  preload?: () => Promise<unknown>;
}) {
  const {
    auth,
    appAuthOk,
    providerAuthChecked,
    providerAuthenticated,
    gateOpen,
  } = useAuthContext();
  const [WorkspaceRoute, setWorkspaceRoute] =
    useState<WorkspaceRouteComponent | null>(null);
  const currentUserCanSetupLocalAdmin =
    auth.isAdmin && auth.email.toLowerCase() === auth.adminEmail.toLowerCase();
  const waitingForAdminSetup =
    !auth.loading &&
    auth.claimed &&
    appAuthOk &&
    !auth.localAdminConfigured &&
    !currentUserCanSetupLocalAdmin;

  useAdminSetupPolling(auth.refresh, waitingForAdminSetup);
  const bootsIntoWorkspace = useWorkspaceBootHint(auth.loading, gateOpen);

  useEffect(() => {
    if (!gateOpen || WorkspaceRoute) return;
    let cancelled = false;
    Promise.all([
      import("@/core/layouts/workspace/WorkspaceLayout.web.tsx"),
      preload?.(),
    ]).then(([module]) => {
      if (!cancelled) setWorkspaceRoute(() => module.WorkspaceRoute);
    });
    return () => {
      cancelled = true;
    };
  }, [gateOpen, WorkspaceRoute, preload]);

  // A returning user gets the workspace outline straight away; anyone whose
  // last visit stopped at a login screen gets the neutral boot screen instead.
  if (auth.loading)
    return bootsIntoWorkspace ? <WorkspaceSkeleton /> : <LoadingScreen />;
  if (!auth.claimed) {
    return (
      <LoginScreen
        mode="claim"
        adminEmail=""
        localAdminConfigured={false}
        googleOAuthEnabled={false}
        onSuccess={auth.refresh}
      />
    );
  }
  if (!appAuthOk) {
    return (
      <LoginScreen
        mode="login"
        adminEmail={auth.adminEmail}
        localAdminConfigured={auth.localAdminConfigured}
        googleOAuthEnabled={auth.googleOAuthEnabled}
        appleOAuthEnabled={auth.appleOAuthEnabled}
        onSuccess={auth.refresh}
      />
    );
  }
  if (!auth.localAdminConfigured) {
    if (currentUserCanSetupLocalAdmin) {
      return (
        <LoginScreen
          mode="legacy-setup"
          adminEmail={auth.email}
          localAdminConfigured={false}
          googleOAuthEnabled={auth.googleOAuthEnabled}
          onSuccess={auth.refresh}
        />
      );
    }
    return <AdminSetupWaiting adminEmail={auth.adminEmail} />;
  }
  // Past this point the destination is the workspace, so the outline stands in
  // for it rather than a spinner.
  if (!providerAuthChecked) return <WorkspaceSkeleton />;
  if (!providerAuthenticated) {
    // Members wait while an administrator completes any module-declared
    // access path. The catalog may expose managed or no-auth gate providers.
    if (auth.isAdmin) {
      return <ProviderLoginScreen />;
    }
    return <ProviderAuthWaiting adminEmail={auth.adminEmail} />;
  }

  if (!WorkspaceRoute) return <WorkspaceSkeleton />;
  return <WorkspaceRoute enabled={gateOpen}>{children}</WorkspaceRoute>;
}
