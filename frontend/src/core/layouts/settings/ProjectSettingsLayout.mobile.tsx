import { View } from "react-native";
import type { ProjectSettingsTab } from "@/core/models/routes";
import { SettingsShell } from "@/core/ui/mobile/SettingsShell";
import { EmptyState } from "@/core/ui/mobile/EmptyState.tsx";
import { Button } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { PROJECT_SETTINGS_TABS } from "@/modules/projects/constants/projectSettingsTabs.mobile.ts";
import type { ProjectSettingsState } from "@/modules/projects/hooks/useProjectSettingsState.ts";
import { ProjectApplicationsPage } from "@/screens/projects/ui/mobile/settings/applications.tsx";
import { ProjectGeneralPage } from "@/screens/projects/ui/mobile/settings/general.tsx";
import { ProjectInfoPage } from "@/screens/projects/ui/mobile/settings/info.tsx";
import { ProjectSecretsPage } from "@/screens/projects/ui/mobile/settings/secrets.tsx";
import { ProjectSharingPage } from "@/screens/projects/ui/mobile/settings/sharing.tsx";

/** One project's settings: the shared project state around its frame and the active tab's page. */
export function ProjectSettingsLayout({
  state,
  onBack,
  onApplicationsSettled,
}: {
  state: ProjectSettingsState;
  onBack: () => void;
  onApplicationsSettled: () => void;
}) {
  const { project, controller, activeTab, selectTab, context } = state;
  const name = project?.name ?? "Project";

  return (
    <>
      <SettingsShell<ProjectSettingsTab>
        title={`${name} settings`}
        groups={[{ label: name, items: PROJECT_SETTINGS_TABS }]}
        activeId={activeTab}
        onSelect={(tab) => void selectTab(tab)}
        onBack={onBack}
        actions={
          <Button
            onClick={() => void controller.refresh()}
            disabled={controller.refreshing}
            accessibilityLabel={
              controller.refreshing
                ? "Refreshing project settings"
                : "Refresh project settings"
            }
            className="h-11 min-w-11 flex-none flex-row items-center justify-center gap-2 rounded-lg px-3"
          >
            <Ico
              name={controller.refreshing ? "Loader" : "RotateCcw"}
              className="h-4 w-4 text-ink-100"
            />
          </Button>
        }
      >
        <View className="gap-4">
          {context ? (
            activeTab === "applications" ? (
              <ProjectApplicationsPage
                onApplicationsSettled={onApplicationsSettled}
              />
            ) : activeTab === "general" ? (
              <ProjectGeneralPage />
            ) : activeTab === "secrets" ? (
              <ProjectSecretsPage />
            ) : activeTab === "sharing" ? (
              <ProjectSharingPage />
            ) : (
              <ProjectInfoPage />
            )
          ) : (
            <EmptyState text="This project is not available." />
          )}
        </View>
      </SettingsShell>
    </>
  );
}
