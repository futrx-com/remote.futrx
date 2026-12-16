import { useIsRecord } from "@/core/hooks/web/useIsRecord.web.ts";
import {
  DecisionButton,
  RequestDetails,
} from "@/modules/chat/ui/web/interactions/InteractionControls.web.tsx";
import type { InteractionFormProps } from "@/modules/chat/models/web/interactions.web.ts";

export function PermissionInteractionForm({
  input,
  disabled,
  onSubmit,
}: InteractionFormProps) {
  const { isRecord } = useIsRecord();

  const permissions = isRecord(input.permissions) ? input.permissions : {};
  return (
    <div class="space-y-3">
      {typeof input.reason === "string" && (
        <p class="text-[13px] text-ink-200">{input.reason}</p>
      )}
      <RequestDetails input={input} />
      <div class="flex flex-wrap gap-2">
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
      </div>
    </div>
  );
}
