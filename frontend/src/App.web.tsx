import { BrowserRouter } from "react-router";
import { useInAppLinks } from "@/core/hooks/web/useInAppLinks.web.ts";
import { AppProviders } from "@/core/providers/web/AppProviders.web.tsx";
import { AuthGate } from "@/modules/auth/ui/web/AuthGate.web.tsx";
import { AppRouter, preloadPages } from "@/router.web.tsx";
import { useViewportHeightSync } from "@/core/hooks/web/useViewportHeightSync.web.ts";
import { useFrontendBuildSync } from "@/modules/server/hooks/useFrontendBuildSync.web.ts";
import { WORKSPACE_LINK_SCOPE } from "@/core/constants/routes.ts";

export function App() {
  useViewportHeightSync();
  useFrontendBuildSync();

  // Bare or non-canonical addresses (`/settings`, `/settings/agents`,
  // `/?chat=<id>`, unknown tabs) are rewritten by useWorkspaceNavigation.
  return (
    <BrowserRouter useTransitions={false}>
      <InAppLinks />
      <AppProviders>
        <AuthGate preload={preloadPages}>
          <AppRouter />
        </AuthGate>
      </AppProviders>
    </BrowserRouter>
  );
}

function InAppLinks() {
  useInAppLinks(WORKSPACE_LINK_SCOPE);
  return null;
}
