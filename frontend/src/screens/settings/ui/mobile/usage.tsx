import { useCallback, useState } from "react";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useUsageDashboard } from "@/modules/usage/hooks/useUsageDashboard.ts";
import { useUsageRebuild } from "@/modules/usage/hooks/useUsageRebuild.ts";
import { UsageSettings } from "@/modules/usage/ui/mobile/UsageSettings.tsx";

/** The Usage settings page (administrators only). */
export function UsageSettingsPage() {
  const { plural } = useTextFormat();
  const rebuildUsage = useUsageRebuild();
  const { auth } = useAuthContext();
  const usageDashboard = useUsageDashboard(auth.isAdmin);
  const [rebuilding, setRebuilding] = useState(false);
  const [rebuildMessage, setRebuildMessage] = useState<string | null>(null);

  const rebuild = useCallback(async () => {
    setRebuilding(true);
    setRebuildMessage(null);
    try {
      const result = await rebuildUsage();
      setRebuildMessage(
        `Rebuilt ${result.records} ${plural(result.records, "record")} from ${result.chats} ${plural(result.chats, "chat")}.`,
      );
      await usageDashboard.refresh();
    } catch (cause) {
      setRebuildMessage(`Rebuild failed: ${(cause as Error).message}`);
    } finally {
      setRebuilding(false);
    }
  }, [usageDashboard]);

  return (
    <UsageSettings
      dashboard={usageDashboard}
      isAdmin={auth.isAdmin}
      onRebuild={rebuild}
      rebuilding={rebuilding}
      rebuildMessage={rebuildMessage}
    />
  );
}
