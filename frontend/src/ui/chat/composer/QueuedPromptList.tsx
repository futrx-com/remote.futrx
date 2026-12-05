import type { QueuedPrompt } from "../../../models/chat";
import { X } from "../../primitives/icons";

export function QueuedPromptList({
  queuedPrompts,
  onRemove,
  paused,
  onResume,
  onRestore,
}: {
  queuedPrompts: QueuedPrompt[];
  onRemove: (id: string, localDraft: boolean) => void;
  paused?: boolean;
  onResume?: () => void;
  onRestore?: (id: string) => void;
}) {
  if (queuedPrompts.length === 0) return null;

  return (
    <div class="px-3 pb-2">
      <div class="w-full rounded-lg border border-line bg-tint p-2">
        <div class="flex items-center justify-between gap-3 px-1 pb-1.5">
          <div class="text-[12px] font-medium text-ink-200">Queue</div>
          {paused && onResume && (
            <button type="button" class="text-[12px] text-ink-100 underline" onClick={onResume}>
              Resume queue
            </button>
          )}
          <div class="text-[11px] text-ink-400">{queuedPrompts.filter((p) => !p.localDraft).length} on server</div>
        </div>
        <div class="flex flex-wrap gap-2">
          {queuedPrompts.map((prompt, index) => (
            <div key={`${prompt.localDraft ? "local" : "remote"}:${prompt.id}`} class="group min-w-0 max-w-full inline-flex items-center gap-2 rounded-md bg-surface border border-line px-2 py-1.5">
              <span class="text-[11px] text-ink-400 flex-none">#{index + 1}</span>
              <span class="text-[12px] text-ink-100 truncate max-w-[260px] sm:max-w-[420px]" title={prompt.text}>
                {prompt.text}
              </span>
              {prompt.stale && <span class="text-[11px] text-ink-300 flex-none" title="The chat was rewound. Review this prompt and send it again if it still applies.">Chat rewound</span>}
              {prompt.localDraft && onRestore && (
                <button type="button" class="text-[12px] text-ink-100 underline" onClick={() => onRestore(prompt.id)}>
                  Edit draft
                </button>
              )}
              {!prompt.stale && prompt.failed && <span class="text-[11px] text-accent-red flex-none" title="The server could not start this prompt. Remove it and try again after checking access and setup.">Failed</span>}
              <button
                type="button"
                onClick={() => onRemove(prompt.id, prompt.localDraft === true)}
                class="w-6 h-6 grid place-items-center rounded text-ink-300 hover:text-accent-red hover:bg-accent-red/10 flex-none"
                aria-label="Remove queued prompt"
                title="Remove queued prompt"
              >
                <X class="w-3 h-3" />
              </button>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
