import { LocationProvider } from "preact-iso";
import { AppProviders } from "@/core/providers/AppProviders.tsx";
import { AuthGate } from "@/modules/auth/ui/web/AuthGate.tsx";
import { AppRouter, preloadPages } from "@/router.tsx";
import { useViewportHeightSync } from "@/core/hooks/useViewportHeightSync.ts";
import { useFrontendBuildSync } from "@/modules/server/hooks/useFrontendBuildSync.ts";
import { WORKSPACE_LINK_SCOPE } from "@/core/constants/routes.ts";

export function App() {
  useViewportHeightSync();
  useFrontendBuildSync();

  // Bare or non-canonical addresses (`/settings`, `/settings/agents`,
  // `/?chat=<id>`, unknown tabs) are rewritten by useWorkspaceNavigation.
  return (
    <LocationProvider scope={WORKSPACE_LINK_SCOPE}>
      <AppProviders>
        <AuthGate preload={preloadPages}>
          <AppRouter />
        </AuthGate>
      </AppProviders>
    </LocationProvider>
  );
}
