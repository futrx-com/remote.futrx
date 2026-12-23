import { useIsRecord } from "@/core/hooks/useIsRecord.ts";
import {
  DecisionButton,
  RequestDetails,
} from "@/modules/chat/ui/mobile/interactions/InteractionControls.tsx";
import type { InteractionFormProps } from "@/modules/chat/models/interactions.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";

export function PermissionInteractionForm({
  input,
  disabled,
  onSubmit,
}: InteractionFormProps) {
  const { isRecord } = useIsRecord();

  const permissions = isRecord(input.permissions) ? input.permissions : {};
  return (
    <Div className="space-y-3">
      {typeof input.reason === "string" && (
        <Span className="text-[13px] text-ink-200">{input.reason}</Span>
      )}
      <RequestDetails input={input} />
      <Div className="flex flex-wrap gap-2">
        <DecisionButton
          disabled={disabled}
          onClick={() =>
            onSubmit({ kind: "grant_permissions", permissions, scope: "turn" })
          }
        >
          Grant for turn
        </DecisionButton>
        <DecisionButton
          disabled={disabled}
          onClick={() =>
            onSubmit({
              kind: "grant_permissions",
              permissions,
              scope: "session",
            })
          }
        >
          Grant for session
        </DecisionButton>
        <DecisionButton
          tone="danger"
          disabled={disabled}
          onClick={() => onSubmit({ kind: "deny_permissions" })}
        >
          Deny
        </DecisionButton>
      </Div>
    </Div>
  );
}
