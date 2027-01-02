import { BrowserRouter } from "react-router";
import { useInAppLinks } from "@/core/hooks/useInAppLinks.web.ts";
import { AppProviders } from "@/core/providers/AppProviders.web.tsx";
import { AuthGate } from "@/core/layouts/auth/AuthGate.web.tsx";
import { AppRouter, preloadPages } from "@/router.web.tsx";
import { useDesktopLinks } from "@/core/hooks/useDesktopLinks.web.ts";
import { useViewportHeightSync } from "@/core/hooks/useViewportHeightSync.web.ts";
import { useFrontendBuildSync } from "@/modules/server/hooks/useFrontendBuildSync.web.ts";
import { WORKSPACE_LINK_SCOPE } from "@/core/constants/routes.ts";

export function App() {
  useViewportHeightSync();
  useFrontendBuildSync();
  useDesktopLinks();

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
