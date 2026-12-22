import { View } from "react-native";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { HarnessAuthSettingsList } from "@/modules/harnesses/ui/mobile/HarnessAuthSettings.tsx";
import { SettingsNotice } from "@/core/ui/mobile/SettingsNotice.tsx";
import { Div, Span } from "@/core/ui/mobile/Dom";

/** The Harnesses settings page. */
export function HarnessesSettingsPage() {
  const { auth } = useAuthContext();
  if (!auth.isAdmin) {
    return (
      <SettingsNotice>
        Harness authentication is managed by server administrators.
      </SettingsNotice>
    );
  }
  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <View className="border-b border-line px-4 py-3">
        <Span
          accessibilityRole="header"
          className="text-[14.5px] font-semibold text-ink-50"
        >
          Harness authentication
        </Span>
        <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
          Configure each harness using its declared host-managed,
          project-external, or no-auth flow.
        </Span>
      </View>
      <Div className="space-y-3 p-3">
        <HarnessAuthSettingsList />
      </Div>
    </Div>
  );
}
