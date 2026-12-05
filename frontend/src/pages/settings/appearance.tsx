import { useUserSettingsContext } from "@/modules/settings/context/UserSettingsContext.tsx";
import { AppearanceSettings } from "@/modules/settings/components/AppearanceSettings.tsx";

/** `/settings/appearance` */
export function AppearanceSettingsPage() {
  const userSettings = useUserSettingsContext();
  return (
    <AppearanceSettings
      theme={userSettings.settings.appearance.theme}
      loading={userSettings.loading}
      saving={userSettings.saving}
      error={userSettings.error}
      onThemeChange={(theme) => void userSettings.setTheme(theme)}
    />
  );
}
