import { AppProviders } from "@/app/AppProviders.tsx";
import { AuthGate } from "@/app/containers/AuthGate.tsx";
import { useViewportHeightSync } from "@/state/hooks/platform/useViewportHeightSync.ts";
import { useFrontendBuildSync } from "@/state/hooks/server/useFrontendBuildSync.ts";

export function App() {
  useViewportHeightSync();
  useFrontendBuildSync();

  return (
    <AppProviders>
      <AuthGate />
    </AppProviders>
  );
}
