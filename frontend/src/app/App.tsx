import { LocationProvider } from "preact-iso";
import { AppProviders } from "@/app/state/AppProviders.tsx";
import { AuthGate } from "@/app/AuthGate.tsx";
import { AppRouter, preloadPages } from "@/app/router.tsx";
import { useViewportHeightSync } from "@/app/hooks/useViewportHeightSync.ts";
import { useFrontendBuildSync } from "@/modules/server/hooks/useFrontendBuildSync.ts";
import { WORKSPACE_LINK_SCOPE } from "@/modules/workspace/services/workspaceNavigation.ts";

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
