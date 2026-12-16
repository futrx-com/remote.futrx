import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { HarnessAuthSettingsList } from "@/modules/harnesses/ui/HarnessAuthSettings.tsx";
import { SettingsNotice } from "@/core/ui/SettingsNotice.tsx";

/** `/settings/harnesses` */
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
    <div class="rounded-card border border-line bg-surface overflow-hidden">
      <div class="px-4 py-3 border-b border-line">
        <div class="text-[14.5px] font-semibold text-ink-50">Harnesses</div>
        <div class="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
          Connect accounts and set how each harness runs across your server.
        </div>
      </div>
      <div class="p-3 space-y-3">
        <HarnessAuthSettingsList />
      </div>
    </div>
  );
}
