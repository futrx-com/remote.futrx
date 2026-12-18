import {
  DecisionButton,
  RequestDetails,
} from "@/modules/chat/ui/web/interactions/InteractionControls.web.tsx";
import type { InteractionFormProps } from "@/modules/chat/models/interactions.ts";

export function ApprovalInteractionForm({
  input,
  disabled,
  supportsCancellation,
  onSubmit,
}: InteractionFormProps & { supportsCancellation: boolean }) {
  return (
    <div className="space-y-3">
      <RequestDetails input={input} />
      <div className="flex flex-wrap gap-2">
        <DecisionButton
          disabled={disabled}
          onClick={() => onSubmit({ kind: "approve", scope: "once" })}
        >
          Allow once
        </DecisionButton>
        <DecisionButton
          disabled={disabled}
          onClick={() => onSubmit({ kind: "approve", scope: "session" })}
        >
          Allow for session
        </DecisionButton>
        <DecisionButton
          tone="danger"
          disabled={disabled}
          onClick={() => onSubmit({ kind: "deny_approval" })}
        >
          Deny
        </DecisionButton>
        {supportsCancellation && (
          <DecisionButton
            disabled={disabled}
            onClick={() => onSubmit({ kind: "cancel_approval" })}
          >
            Cancel request
          </DecisionButton>
        )}
      </div>
      <p className="text-[10px] text-ink-400">
        “Allow for session” applies to matching requests in this agent session.
      </p>
    </div>
  );
}
