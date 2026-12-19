import { useState } from "react";
import {
  DecisionButton,
  RequestDetails,
} from "@/modules/chat/ui/mobile/interactions/InteractionControls.tsx";
import type { InteractionFormProps } from "@/modules/chat/models/interactions.ts";
import { Div, Input, Span } from "@/core/ui/mobile/Dom";

export function ElicitationInteractionForm({
  input,
  disabled,
  onSubmit,
}: InteractionFormProps) {
  const [content, setContent] = useState("{}");
  const [error, setError] = useState("");

  function accept() {
    try {
      onSubmit({ kind: "accept_elicitation", content: JSON.parse(content) });
    } catch {
      setError("Enter valid JSON content.");
    }
  }

  return (
    <Div className="space-y-3">
      <RequestDetails input={input} />
      <Input
        multiline
        value={content}
        editable={!disabled}
        onChangeText={setContent}
        className="min-h-24 w-full align-top rounded-control border border-line bg-canvas p-2 font-mono text-[11px] text-ink-100"
        accessibilityLabel="Elicitation response JSON"
      />
      {error && <Span className="text-[11px] text-accent-red">{error}</Span>}
      <Div className="flex flex-wrap gap-2">
        <DecisionButton disabled={disabled} onClick={accept}>
          Accept
        </DecisionButton>
        <DecisionButton
          tone="danger"
          disabled={disabled}
          onClick={() => onSubmit({ kind: "decline_elicitation" })}
        >
          Decline
        </DecisionButton>
        <DecisionButton
          disabled={disabled}
          onClick={() => onSubmit({ kind: "cancel_elicitation" })}
        >
          Cancel
        </DecisionButton>
      </Div>
    </Div>
  );
}
