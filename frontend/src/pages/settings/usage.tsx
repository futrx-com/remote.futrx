import { useCallback, useState } from "preact/hooks";
import { usageApi } from "@/modules/usage/transport/http/usageApi.ts";
import { plural } from "@/core/utils/plural.ts";
import { useAuthContext } from "@/modules/auth/state/AuthContext.tsx";
import { useUsageDashboard } from "@/modules/usage/hooks/useUsageDashboard.ts";
import { UsageSettings } from "@/modules/usage/components/UsageSettings.tsx";

/** `/settings/usage` (administrators only) */
export function UsageSettingsPage() {
  const { auth } = useAuthContext();
  const usageDashboard = useUsageDashboard(auth.isAdmin);
  const [rebuilding, setRebuilding] = useState(false);
  const [rebuildMessage, setRebuildMessage] = useState<string | null>(null);

  const rebuild = useCallback(async () => {
    setRebuilding(true);
    setRebuildMessage(null);
    try {
      const result = await usageApi.rebuild();
      setRebuildMessage(
        `Rebuilt ${result.records} ${plural(result.records, "record")} from ${result.chats} ${plural(result.chats, "chat")}.`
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
