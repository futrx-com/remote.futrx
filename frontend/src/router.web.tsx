import { Route, Router, lazy } from "preact-iso";

// Pages load lazily so the sign-in screens stay small; AuthGate fetches them
// alongside the workspace shell once the gate opens.
const ChatPage = lazy(() =>
  import("@/screens/chat/ui/web/screen").then((m) => m.ChatPage),
);

const GlobalSettingsLayout = lazy(() =>
  import("@/core/layouts/web/settings/GlobalSettingsLayout.web.tsx").then(
    (m) => m.GlobalSettingsLayout,
  ),
);
const AppearanceSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/appearance").then(
    (m) => m.AppearanceSettingsPage,
  ),
);
const NotificationsSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/notifications").then(
    (m) => m.NotificationsSettingsPage,
  ),
);
const HarnessesSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/harnesses").then(
    (m) => m.HarnessesSettingsPage,
  ),
);
const UsageSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/usage").then((m) => m.UsageSettingsPage),
);
const UsersSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/users").then((m) => m.UsersSettingsPage),
);
const PermissionsSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/permissions").then(
    (m) => m.PermissionsSettingsPage,
  ),
);
const AuditSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/audit").then((m) => m.AuditSettingsPage),
);
const SecuritySettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/security").then(
    (m) => m.SecuritySettingsPage,
  ),
);
const ApplicationsSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/applications").then(
    (m) => m.ApplicationsSettingsPage,
  ),
);
const UpdatesSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/updates").then(
    (m) => m.UpdatesSettingsPage,
  ),
);
const InfoSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/info").then((m) => m.InfoSettingsPage),
);
const EmailSettingsPage = lazy(() =>
  import("@/screens/settings/ui/web/email").then((m) => m.EmailSettingsPage),
);

const ProjectSettingsRoute = lazy(() =>
  import("@/modules/projects/state/memory/web/ProjectSettingsRoute.web.tsx").then(
    (m) => m.ProjectSettingsRoute,
  ),
);
const ProjectInfoPage = lazy(() =>
  import("@/screens/projects/ui/web/settings/info").then(
    (m) => m.ProjectInfoPage,
  ),
);
const ProjectGeneralPage = lazy(() =>
  import("@/screens/projects/ui/web/settings/general").then(
    (m) => m.ProjectGeneralPage,
  ),
);
const ProjectSecretsPage = lazy(() =>
  import("@/screens/projects/ui/web/settings/secrets").then(
    (m) => m.ProjectSecretsPage,
  ),
);
const ProjectApplicationsPage = lazy(() =>
  import("@/screens/projects/ui/web/settings/applications").then(
    (m) => m.ProjectApplicationsPage,
  ),
);
const ProjectSharingPage = lazy(() =>
  import("@/screens/projects/ui/web/settings/sharing").then(
    (m) => m.ProjectSharingPage,
  ),
);

const PAGES = [
  ChatPage,
  GlobalSettingsLayout,
  AppearanceSettingsPage,
  NotificationsSettingsPage,
  HarnessesSettingsPage,
  UsageSettingsPage,
  UsersSettingsPage,
  PermissionsSettingsPage,
  AuditSettingsPage,
  SecuritySettingsPage,
  ApplicationsSettingsPage,
  UpdatesSettingsPage,
  InfoSettingsPage,
  EmailSettingsPage,
  ProjectSettingsRoute,
  ProjectInfoPage,
  ProjectGeneralPage,
  ProjectSecretsPage,
  ProjectApplicationsPage,
  ProjectSharingPage,
];
export const preloadPages = () =>
  Promise.all(PAGES.map((page) => page.preload()));

/** Every route in the app. Nested routes render inside their layout's own `<Router>`. */
export function AppRouter() {
  return (
    <Router>
      <Route path="/chats/*" component={ChatPage} />

      <Route path="/settings/*" component={GlobalSettingsLayout}>
        <Route path="/appearance" component={AppearanceSettingsPage} />
        <Route path="/notifications" component={NotificationsSettingsPage} />
        <Route path="/harnesses" component={HarnessesSettingsPage} />
        <Route path="/usage" component={UsageSettingsPage} />
        <Route path="/users" component={UsersSettingsPage} />
        <Route path="/permissions" component={PermissionsSettingsPage} />
        <Route path="/audit" component={AuditSettingsPage} />
        <Route path="/security" component={SecuritySettingsPage} />
        <Route path="/applications" component={ApplicationsSettingsPage} />
        <Route path="/updates" component={UpdatesSettingsPage} />
        <Route path="/info" component={InfoSettingsPage} />
        <Route path="/email" component={EmailSettingsPage} />
      </Route>

      <Route
        path="/projects/:projectId/settings/*"
        component={ProjectSettingsRoute}
      >
        <Route path="/info" component={ProjectInfoPage} />
        <Route path="/general" component={ProjectGeneralPage} />
        <Route path="/secrets" component={ProjectSecretsPage} />
        <Route path="/applications" component={ProjectApplicationsPage} />
        <Route path="/sharing" component={ProjectSharingPage} />
      </Route>

      <Route default component={ChatPage} />
    </Router>
  );
}
