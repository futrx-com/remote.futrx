import { ArrowUp, Clock, Square } from "@/core/ui/web/icons.web.tsx";

export function SendControls({
  streaming,
  hasContent,
  canSend,
  disconnected,
  onCancel,
}: {
  streaming: boolean;
  hasContent: boolean;
  canSend: boolean;
  disconnected: boolean;
  onCancel: () => void;
}) {
  // While the agent works the primary button is Stop. Typing a follow-up
  // brings the queue button back beside it.
  const showSubmit = !streaming || hasContent;
  return (
    <div className="codex-send-controls flex flex-none items-center gap-1.5">
      {streaming && (
        <button
          type="button"
          onClick={onCancel}
          className="codex-cancel-button pressable grid h-9 w-9 flex-none place-items-center rounded-full
                 bg-ink-50 text-canvas hover:opacity-90"
          aria-label="Cancel"
          title="Stop generating (Esc)"
        >
          <Square className="h-3 w-3 fill-current" />
        </button>
      )}
      {showSubmit && (
        <button
          type="submit"
          disabled={!canSend}
          className="codex-send-button pressable grid h-9 w-9 flex-none place-items-center rounded-full
                 hover:brightness-110"
          aria-label={streaming ? "Queue prompt" : "Send"}
          title={
            canSend
              ? streaming
                ? "Queue prompt"
                : "Send"
              : disconnected
                ? "Connecting"
                : "Send"
          }
        >
          {streaming ? (
            <Clock className="h-4 w-4" />
          ) : (
            <ArrowUp className="h-4 w-4" />
          )}
        </button>
      )}
    </div>
  );
}
