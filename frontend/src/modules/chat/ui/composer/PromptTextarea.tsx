import type { RefObject } from "preact";

export function PromptTextarea({
  textareaRef,
  text,
  uploading,
  streaming,
  disconnected,
  onTextChange,
  onDismissSuggestions,
  onPaste,
  onSend,
  onKeyDown,
}: {
  textareaRef: RefObject<HTMLTextAreaElement>;
  text: string;
  uploading: boolean;
  streaming: boolean;
  disconnected: boolean;
  onDismissSuggestions: () => void;
  onTextChange: (text: string) => void;
  onPaste: (event: ClipboardEvent) => void;
  onSend: () => void;
  // Return true to signal the key was handled (e.g. by the slash palette) so
  // the default composer handling below is skipped.
  onKeyDown?: (event: KeyboardEvent) => boolean;
}) {
  // Touch keyboards need Return for multiline prompts; sending has its own button.
  const touchInput =
    typeof window !== "undefined" &&
    window.matchMedia("(pointer: coarse)").matches;

  return (
    <textarea
      ref={textareaRef}
      dir="auto"
      value={text}
      onInput={(event) =>
        onTextChange((event.currentTarget as HTMLTextAreaElement).value)
      }
      onPointerDown={onDismissSuggestions}
      onBlur={onDismissSuggestions}
      onKeyDown={(event) => {
        const touchReturn =
          touchInput &&
          event.key === "Enter" &&
          !event.ctrlKey &&
          !event.metaKey;
        if (!touchReturn && onKeyDown?.(event)) return;
        if (
          event.key === "Enter" &&
          (!touchInput || event.ctrlKey || event.metaKey) &&
          !event.shiftKey &&
          !event.isComposing
        ) {
          event.preventDefault();
          onSend();
        }
      }}
      onPaste={(event) => onPaste(event as ClipboardEvent)}
      rows={1}
      enterkeyhint={touchInput ? "enter" : "send"}
      aria-label="Message"
      aria-keyshortcuts={
        touchInput
          ? "Control+Enter Meta+Enter"
          : "Enter Control+Enter Meta+Enter"
      }
      autocomplete="off"
      autocapitalize="off"
      autocorrect="off"
      spellcheck={false}
      placeholder={
        uploading
          ? "Uploading..."
          : streaming
            ? touchInput
              ? "Queue a follow-up"
              : "Queue next prompt while the agent is working"
            : disconnected
              ? "Connecting..."
              : "Describe what you want to do"
      }
      disabled={disconnected}
      class="codex-composer-textarea w-full resize-none border-0 bg-transparent px-1.5 py-1.5
             text-[16px] leading-relaxed text-ink-100 placeholder:text-ink-400
             focus:outline-none disabled:opacity-60
             min-h-[48px] max-h-[220px] sm:text-[15px]"
    />
  );
}
