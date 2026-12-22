import { View } from "react-native";
import { useState } from "react";
import type { SecurityAlertSummary } from "@/modules/auth/models/security.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function SecurityAlertBanner({
  alert,
  onAck,
}: {
  alert: SecurityAlertSummary;
  onAck: () => Promise<void>;
}) {
  const [acking, setAcking] = useState(false);
  return (
    <Div className="flex items-start gap-3 rounded-lg border border-accent-yellow/30 bg-accent-yellow/[0.08] p-3">
      <Ico
        name="AlertCircle"
        className="mt-0.5 h-4 w-4 flex-none text-accent-yellow"
      />
      <View className="min-w-0 flex-1">
        <Span className="text-[13px] font-medium text-ink-50">
          A recent sign-in used a recovery code instead of your authenticator
          app.
        </Span>
        <Span className="mt-1 text-[12px] text-ink-300">
          {new Date(alert.occurredAt * 1000).toLocaleString()} ·{" "}
          {alert.ip || "unknown IP"}
        </Span>
      </View>
      <Button
        disabled={acking}
        onClick={async () => {
          setAcking(true);
          try {
            await onAck();
          } finally {
            setAcking(false);
          }
        }}
        className="h-8 items-center justify-center rounded bg-tint-strong px-2.5 text-[12px] font-medium text-ink-100"
      >
        Acknowledge
      </Button>
    </Div>
  );
}
