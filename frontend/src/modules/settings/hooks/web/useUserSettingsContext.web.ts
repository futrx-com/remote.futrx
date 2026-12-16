import { useContext } from "preact/hooks";
import { UserSettingsContext } from "@/modules/settings/state/memory/web/UserSettingsContext.web.tsx";
import type { UserSettingsContextValue } from "@/modules/settings/state/memory/web/UserSettingsContext.web.tsx";

/** Reads the UserSettings state; components use this instead of the context itself. */
export function useUserSettingsContext(): UserSettingsContextValue {
  const value = useContext(UserSettingsContext);
  if (!value)
    throw new Error(
      "useUserSettingsContext must be used inside UserSettingsProvider",
    );
  return value;
}
