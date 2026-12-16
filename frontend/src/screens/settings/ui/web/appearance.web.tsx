import { useUserSettingsContext } from "@/modules/settings/hooks/web/useUserSettingsContext.web.ts";
import { AppearanceSettings } from "@/modules/settings/ui/web/AppearanceSettings.web.tsx";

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
