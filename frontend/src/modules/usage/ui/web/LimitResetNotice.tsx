import { RotateCcw } from "@/core/ui/web/icons.tsx";
import { useLimitResetNotice } from "@/modules/usage/hooks/useLimitResetNotice.ts";

/** Tells an administrator about limit resets that became available. */
export function LimitResetNotice({
  onOpen,
  compact,
}: {
  onOpen: () => void;
  compact?: boolean;
}) {
  const { items, dismiss } = useLimitResetNotice();
  if (items.length === 0) return null;

  if (compact) {
    return (
      <button
        type="button"
        onClick={onOpen}
        aria-label="Limit resets available"
        title="Limit resets available"
        className="pressable grid size-8 flex-none place-items-center rounded-lg border border-line bg-raised text-ink-50 hover:bg-tint-strong"
      >
        <RotateCcw className="size-4" aria-hidden="true" />
      </button>
    );
  }
  return (
    <section
      aria-label="Limit resets available"
      className="mx-3 mb-2 flex-none rounded-panel border border-line bg-raised p-3.5"
    >
      <h2 className="flex items-center gap-2 text-sm font-semibold text-ink-50">
        <RotateCcw className="h-4 w-4 flex-none" aria-hidden="true" />
        Limit resets available
      </h2>
      <ul className="mt-1.5 max-h-40 space-y-1.5 overflow-y-auto">
        {items.map((item) => (
          <li key={item.key} className="text-xs leading-4">
            <span className="block truncate font-medium text-ink-100">
              {item.account}
            </span>
            <span className="text-ink-300">{item.summary}</span>
          </li>
        ))}
      </ul>
      <div className="mt-3 flex gap-2">
        <button
          type="button"
          onClick={dismiss}
          className="pressable h-8 flex-1 rounded-full text-xs font-medium text-ink-300 hover:bg-tint-strong hover:text-ink-50 max-md:h-11"
        >
          Dismiss
        </button>
        <button
          type="button"
          onClick={onOpen}
          className="pressable h-8 flex-1 rounded-full bg-tint-strong text-xs font-medium text-ink-50 hover:bg-tint-active max-md:h-11"
        >
          View resets
        </button>
      </div>
    </section>
  );
}
