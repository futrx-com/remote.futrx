import { useCallback, useEffect, useMemo, useState } from "react";
import type {
  AppearanceTheme,
  ChatSettings,
  UserSettings,
} from "@/modules/settings/models/settings.ts";
import { settingsService } from "@/modules/settings/services/settingsService.ts";
import { DEFAULT_USER_SETTINGS } from "@/modules/settings/constants/settings.ts";
import { appearanceThemeState } from "@/modules/settings/state/appearanceThemeState";
import type { UserSettingsContextValue } from "@/modules/settings/models/userSettingsContext.ts";

/**
 * The defaults, with appearance taken from what this browser last applied.
 *
 * The built-in default is "system", and using it before the server answers
 * repaints a light-theme user's app in dark for the length of the round-trip —
 * on every load, and again whenever the gate closes. Worse, applying it also
 * caches "system", so the next cold boot paints its very first frame wrong too.
 */
function settingsFromCachedAppearance(): UserSettings {
  return {
    ...DEFAULT_USER_SETTINGS,
    appearance: {
      ...DEFAULT_USER_SETTINGS.appearance,
      theme: appearanceThemeState.remembered(),
    },
  };
}

export function useUserSettings(gateOpen: boolean): UserSettingsContextValue {
  ////////////////
  // Local State
  ////////////////
  const [settings, setSettings] = useState<UserSettings>(
    settingsFromCachedAppearance,
  );
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  ////////////////
  // Handlers
  ////////////////
  const refresh = useCallback(async () => {
    if (!gateOpen) {
      setSettings(settingsFromCachedAppearance());
      setLoading(false);
      setError(null);
      return;
    }

    setLoading(true);
    try {
      setSettings(await settingsService.fetch());
      setError(null);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setLoading(false);
    }
  }, [gateOpen]);

  const setTheme = useCallback(
    async (theme: AppearanceTheme) => {
      const previous = settings;
      setSettings({
        ...settings,
        appearance: { ...settings.appearance, theme },
      });
      setSaving(true);
      try {
        setSettings(await settingsService.update({ appearance: { theme } }));
        setError(null);
      } catch (e) {
        setSettings(previous);
        setError((e as Error).message);
      } finally {
        setSaving(false);
      }
    },
    [settings],
  );

  const setChatSettings = useCallback(
    async (projectId: string | undefined, chat: Partial<ChatSettings>) => {
      const previous = settings;
      if (projectId) {
        const next = {
          ...(settings.projectChats[projectId] ?? settings.projectChat),
          ...chat,
        };
        setSettings({
          ...settings,
          projectChat: next,
          projectChats: { ...settings.projectChats, [projectId]: next },
        });
      } else {
        setSettings({ ...settings, chat: { ...settings.chat, ...chat } });
      }
      setSaving(true);
      try {
        setSettings(
          await settingsService.update(
            projectId ? { projectChats: { [projectId]: chat } } : { chat },
          ),
        );
        setError(null);
      } catch (e) {
        setSettings(previous);
        setError((e as Error).message);
      } finally {
        setSaving(false);
      }
    },
    [settings],
  );

  ////////////////
  // Effects
  ////////////////
  useEffect(() => {
    void refresh();
  }, [refresh]);

  useEffect(() => {
    appearanceThemeState.apply(settings.appearance.theme);
    return appearanceThemeState.observeSystemChanges(settings.appearance.theme);
  }, [settings.appearance.theme]);

  ////////////////
  // Context Value
  ////////////////
  return useMemo<UserSettingsContextValue>(
    () => ({
      settings,
      loading,
      saving,
      error,
      refresh,
      setTheme,
      setChatSettings,
    }),
    [settings, loading, saving, error, refresh, setTheme, setChatSettings],
  );
}
