import { useState } from "react";
import {
  DecisionButton,
  RequestDetails,
} from "@/modules/chat/ui/mobile/interactions/InteractionControls.tsx";
import type { InteractionFormProps } from "@/modules/chat/models/interactions.ts";
import { Div, Input, Span } from "@/core/ui/mobile/Dom";

export function GenericInteractionForm({
  input,
  disabled,
  onSubmit,
}: InteractionFormProps) {
  const [result, setResult] = useState("null");
  const [error, setError] = useState("");

  function submit() {
    try {
      onSubmit({ kind: "submit_provider_result", result: JSON.parse(result) });
    } catch {
      setError("Enter a valid JSON result.");
    }
  }

  return (
    <Div className="space-y-3">
      <Span className="text-[12px] text-ink-300">
        This provider request has no dedicated Remote form. Review it and return
        an explicit JSON result.
      </Span>
      <RequestDetails input={input} />
      <Input
        multiline
        value={result}
        editable={!disabled}
        onChangeText={setResult}
        className="min-h-20 w-full align-top rounded-control border border-line bg-canvas p-2 font-mono text-[11px] text-ink-100"
        accessibilityLabel="Provider request result JSON"
      />
      {error && <Span className="text-[11px] text-accent-red">{error}</Span>}
      <Div className="flex flex-wrap gap-2">
        <DecisionButton disabled={disabled} onClick={submit}>
          Send result
        </DecisionButton>
        <DecisionButton
          tone="danger"
          disabled={disabled}
          onClick={() => onSubmit({ kind: "decline_unsupported" })}
        >
          Decline as unsupported
        </DecisionButton>
      </Div>
    </Div>
  );
}
