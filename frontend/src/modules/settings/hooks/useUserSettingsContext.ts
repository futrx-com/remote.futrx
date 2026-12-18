import { useContext } from "react";
import { UserSettingsContext } from "@/modules/settings/state/userSettingsValue.ts";
import type { UserSettingsContextValue } from "@/modules/settings/models/userSettingsContext.ts";

/** Reads the UserSettings state; components use this instead of the context itself. */
export function useUserSettingsContext(): UserSettingsContextValue {
  const value = useContext(UserSettingsContext);
  if (!value)
    throw new Error(
      "useUserSettingsContext must be used inside UserSettingsProvider",
    );
  return value;
}
