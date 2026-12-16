import { useTextFormat } from "@/core/hooks/web/useTextFormat.web.ts";
import { useCallback, useState } from "preact/hooks";
import { useUsageRebuild } from "@/modules/usage/hooks/web/useUsageRebuild.web.ts";

import { useAuthContext } from "@/modules/auth/hooks/web/useAuthContext.web.ts";
import { useUsageDashboard } from "@/modules/usage/hooks/web/useUsageDashboard.web.ts";
import { UsageSettings } from "@/modules/usage/ui/web/UsageSettings.web.tsx";

/** `/settings/usage` (administrators only) */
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
