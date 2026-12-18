import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { HarnessAuthSettingsList } from "@/modules/harnesses/ui/web/HarnessAuthSettings.web.tsx";
import { SettingsNotice } from "@/core/ui/web/SettingsNotice.web.tsx";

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
    <div className="rounded-card border border-line bg-surface overflow-hidden">
      <div className="px-4 py-3 border-b border-line">
        <div className="text-[14.5px] font-semibold text-ink-50">
          Harness authentication
        </div>
        <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
          Configure each harness using its declared host-managed,
          project-external, or no-auth flow.
        </div>
      </div>
      <div className="p-3 space-y-3">
        <HarnessAuthSettingsList />
      </div>
    </div>
  );
}
