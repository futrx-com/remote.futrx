import type { QueuedPrompt } from "@/modules/chat/models/chat.ts";
import { X } from "@/core/ui/web/icons.web.tsx";

export function QueuedPromptList({
  queuedPrompts,
  onRemove,
}: {
  queuedPrompts: QueuedPrompt[];
  onRemove: (id: string) => void;
}) {
  if (queuedPrompts.length === 0) return null;

  return (
    <div className="px-3 pb-2">
      <div className="w-full rounded-lg border border-line bg-tint p-2">
        <div className="flex items-center justify-between gap-3 px-1 pb-1.5">
          <div className="text-[12px] font-medium text-ink-200">Queue</div>
          <div className="text-[11px] text-ink-400">
            {queuedPrompts.length} waiting
          </div>
        </div>
        <div className="flex flex-wrap gap-2">
          {queuedPrompts.map((prompt, index) => (
            <div
              key={prompt.id}
              className="group min-w-0 max-w-full inline-flex items-center gap-2 rounded-md bg-surface border border-line px-2 py-1.5"
            >
              <span className="text-[11px] text-ink-400 flex-none">
                #{index + 1}
              </span>
              <span
                className="text-[12px] text-ink-100 truncate max-w-[260px] sm:max-w-[420px]"
                title={prompt.text}
              >
                {prompt.text}
              </span>
              <button
                type="button"
                onClick={() => onRemove(prompt.id)}
                className="w-6 h-6 grid place-items-center rounded text-ink-300 hover:text-accent-red hover:bg-accent-red/10 flex-none"
                aria-label="Remove queued prompt"
                title="Remove queued prompt"
              >
                <X className="w-3 h-3" />
              </button>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
