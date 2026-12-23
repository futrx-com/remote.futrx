import { useUserSettingsContext } from "@/modules/settings/hooks/useUserSettingsContext.ts";
import { AppearanceSettings } from "@/modules/settings/ui/mobile/AppearanceSettings.tsx";

/** The Appearance settings page. */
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
