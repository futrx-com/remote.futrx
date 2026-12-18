import { type ReactNode } from "react";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useUserSettings } from "@/modules/settings/hooks/useUserSettings.ts";
import { UserSettingsContext } from "@/modules/settings/state/userSettingsValue.ts";

export function UserSettingsProvider({ children }: { children: ReactNode }) {
  const { gateOpen } = useAuthContext();
  const value = useUserSettings(gateOpen);

  return (
    <UserSettingsContext.Provider value={value}>
      {children}
    </UserSettingsContext.Provider>
  );
}
