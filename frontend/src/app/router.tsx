import { Route, Router, lazy } from "preact-iso";
import {
  PROJECT_SETTINGS_TABS,
  SETTINGS_TABS,
  WORKSPACE_ROUTES,
} from "@/app/routes.ts";

// Pages load lazily so the sign-in screens stay small; AuthGate fetches them
// alongside the workspace shell once the gate opens. The pages themselves are
// declared by each module in its own router.tsx (see app/routes.ts).
const SettingsLayout = lazy(() =>
  import("@/app/layouts/SettingsLayout.tsx").then((m) => m.SettingsLayout),
);
const ProjectSettingsRoute = lazy(() =>
  import("@/app/state/ProjectSettingsProviders.tsx").then(
    (m) => m.ProjectSettingsRoute,
  ),
);

const FALLBACK = WORKSPACE_ROUTES.find((route) => route.fallback);

export const preloadPages = () =>
  Promise.all([
    SettingsLayout.preload(),
    ProjectSettingsRoute.preload(),
    ...[...WORKSPACE_ROUTES, ...SETTINGS_TABS, ...PROJECT_SETTINGS_TABS].map(
      (route) => route.page.preload(),
    ),
  ]);

/** Every route in the app. Nested routes render inside their layout's own `<Router>`. */
export function AppRouter() {
  return (
    <Router>
      {WORKSPACE_ROUTES.map((route) => (
        <Route key={route.path} path={route.path} component={route.page} />
      ))}

      <Route path="/settings/*" component={SettingsLayout}>
        {SETTINGS_TABS.map((tab) => (
          <Route key={tab.id} path={`/${tab.id}`} component={tab.page} />
        ))}
      </Route>

      <Route
        path="/projects/:projectId/settings/*"
        component={ProjectSettingsRoute}
      >
        {PROJECT_SETTINGS_TABS.map((tab) => (
          <Route key={tab.id} path={`/${tab.id}`} component={tab.page} />
        ))}
      </Route>

      {FALLBACK
        ? [<Route key="fallback" default component={FALLBACK.page} />]
        : []}
    </Router>
  );
}
