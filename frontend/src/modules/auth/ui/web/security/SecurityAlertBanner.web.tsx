import { useState } from "react";
import type { SecurityAlertSummary } from "@/modules/auth/models/security.ts";
import { AlertCircle } from "@/core/ui/web/icons.web.tsx";

export function SecurityAlertBanner({
  alert,
  onAck,
}: {
  alert: SecurityAlertSummary;
  onAck: () => Promise<void>;
}) {
  const [acking, setAcking] = useState(false);
  return (
    <div className="rounded-lg border border-accent-yellow/30 bg-accent-yellow/[0.08] p-3 flex items-start gap-3">
      <AlertCircle className="w-4 h-4 text-accent-yellow flex-none mt-0.5" />
      <div className="flex-1 min-w-0">
        <div className="text-[13px] font-medium text-ink-50">
          A recent sign-in used a recovery code instead of your authenticator
          app.
        </div>
        <div className="text-[12px] text-ink-300 mt-1">
          {new Date(alert.occurredAt * 1000).toLocaleString()} ·{" "}
          {alert.ip || "unknown IP"}
        </div>
      </div>
      <button
        type="button"
        disabled={acking}
        onClick={async () => {
          setAcking(true);
          try {
            await onAck();
          } finally {
            setAcking(false);
          }
        }}
        className="h-8 px-2.5 rounded bg-tint-strong hover:bg-tint-active text-ink-100 text-[12px] font-medium disabled:opacity-50"
      >
        Acknowledge
      </button>
    </div>
  );
}
