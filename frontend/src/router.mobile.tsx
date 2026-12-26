import { Platform } from "react-native";
import Remote from "./screens/auth/ui/mobile/screen";
import { Welcome } from "./screens/auth/ui/mobile/Welcome";
import ConnectScreen from "./screens/connect/ui/mobile/screen";
import { AppProviders } from "./core/providers/AppProviders.mobile";
import { ProjectSettingsProvider } from "./core/providers/ProjectSettingsProvider.mobile";
import { GlobalSettingsLayout } from "./core/layouts/settings/GlobalSettingsLayout.mobile";
import { ProjectSettingsLayout } from "./core/layouts/settings/ProjectSettingsLayout.mobile";
import { CreateProjectModal } from "./modules/projects/ui/mobile/CreateProjectModal";
import type { AuthSlots } from "./core/layouts/workspace/slots.mobile";

const slots: AuthSlots = {
  Welcome,
  Connect: ConnectScreen,
  workspace: {
    Providers: AppProviders,
    GlobalSettings: GlobalSettingsLayout,
    ProjectSettings: ({ source, onBack, onApplicationsSettled }) => (
      <ProjectSettingsProvider source={source}>
        {(state) => (
          <ProjectSettingsLayout
            state={state}
            onBack={onBack}
            onApplicationsSettled={onApplicationsSettled}
          />
        )}
      </ProjectSettingsProvider>
    ),
    CreateProject: CreateProjectModal,
  },
};

export default function MobileRouter() {
  const section = Platform.OS === "web" ? window.location.pathname : "";
  return (
    <Remote
      slots={slots}
      tab={
        section === "/settings"
          ? "appearance"
          : section === "/applications"
            ? "applications"
            : undefined
      }
    />
  );
}
