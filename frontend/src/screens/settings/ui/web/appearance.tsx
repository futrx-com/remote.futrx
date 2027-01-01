import { useUserSettingsContext } from "@/modules/settings/hooks/useUserSettingsContext.ts";
import { useTextSize } from "@/modules/settings/hooks/useTextSize.web.ts";
import { AppearanceSettings } from "@/modules/settings/ui/web/AppearanceSettings.tsx";

/** `/settings/appearance` */
export function AppearanceSettingsPage() {
  const userSettings = useUserSettingsContext();
  const { textSize, chooseTextSize } = useTextSize();
  return (
    <AppearanceSettings
      theme={userSettings.settings.appearance.theme}
      textSize={textSize}
      onTextSizeChange={chooseTextSize}
      loading={userSettings.loading}
      saving={userSettings.saving}
      error={userSettings.error}
      onThemeChange={(theme) => void userSettings.setTheme(theme)}
    />
  );
}
