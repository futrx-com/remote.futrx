import { Route, Router, lazy } from "preact-iso";

// Pages load lazily so the sign-in screens stay small; AuthGate fetches them
// alongside the workspace shell once the gate opens.
const ChatPage = lazy(() =>
  import("@/pages/chat/page.tsx").then((m) => m.ChatPage),
);

const GlobalSettingsLayout = lazy(() =>
  import("@/core/layouts/settings/GlobalSettingsLayout.tsx").then(
    (m) => m.GlobalSettingsLayout,
  ),
);
const AppearanceSettingsPage = lazy(() =>
  import("@/pages/settings/appearance.tsx").then(
    (m) => m.AppearanceSettingsPage,
  ),
);
const NotificationsSettingsPage = lazy(() =>
  import("@/pages/settings/notifications.tsx").then(
    (m) => m.NotificationsSettingsPage,
  ),
);
const HarnessesSettingsPage = lazy(() =>
  import("@/pages/settings/harnesses.tsx").then((m) => m.HarnessesSettingsPage),
);
const UsageSettingsPage = lazy(() =>
  import("@/pages/settings/usage.tsx").then((m) => m.UsageSettingsPage),
);
const UsersSettingsPage = lazy(() =>
  import("@/pages/settings/users.tsx").then((m) => m.UsersSettingsPage),
);
const PermissionsSettingsPage = lazy(() =>
  import("@/pages/settings/permissions.tsx").then(
    (m) => m.PermissionsSettingsPage,
  ),
);
const AuditSettingsPage = lazy(() =>
  import("@/pages/settings/audit.tsx").then((m) => m.AuditSettingsPage),
);
const SecuritySettingsPage = lazy(() =>
  import("@/pages/settings/security.tsx").then((m) => m.SecuritySettingsPage),
);
const ApplicationsSettingsPage = lazy(() =>
  import("@/pages/settings/applications.tsx").then(
    (m) => m.ApplicationsSettingsPage,
  ),
);
const UpdatesSettingsPage = lazy(() =>
  import("@/pages/settings/updates.tsx").then((m) => m.UpdatesSettingsPage),
);
const InfoSettingsPage = lazy(() =>
  import("@/pages/settings/info.tsx").then((m) => m.InfoSettingsPage),
);
const EmailSettingsPage = lazy(() =>
  import("@/pages/settings/email.tsx").then((m) => m.EmailSettingsPage),
);

const ProjectSettingsRoute = lazy(() =>
  import("@/modules/projects/state/memory/ProjectSettingsRoute.tsx").then(
    (m) => m.ProjectSettingsRoute,
  ),
);
const ProjectInfoPage = lazy(() =>
  import("@/pages/projects/settings/info.tsx").then((m) => m.ProjectInfoPage),
);
const ProjectGeneralPage = lazy(() =>
  import("@/pages/projects/settings/general.tsx").then(
    (m) => m.ProjectGeneralPage,
  ),
);
const ProjectSecretsPage = lazy(() =>
  import("@/pages/projects/settings/secrets.tsx").then(
    (m) => m.ProjectSecretsPage,
  ),
);
const ProjectApplicationsPage = lazy(() =>
  import("@/pages/projects/settings/applications.tsx").then(
    (m) => m.ProjectApplicationsPage,
  ),
);
const ProjectSharingPage = lazy(() =>
  import("@/pages/projects/settings/sharing.tsx").then(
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
