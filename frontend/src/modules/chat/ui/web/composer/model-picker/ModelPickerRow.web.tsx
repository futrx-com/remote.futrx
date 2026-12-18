import { Check, Star } from "@/core/ui/web/icons.web.tsx";
import { ProviderIcon } from "@/core/ui/web/ProviderIcon.web.tsx";
import type { ModelPickerEntry } from "@/modules/chat/models/modelPicker.ts";

const SHORTCUT_ROWS = 9;

export function ModelPickerRow({
  row,
  index,
  listId,
  highlighted,
  selected,
  currentSelection,
  blocked,
  details,
  starred,
  isMac,
  onChoose,
  onHighlight,
  onToggleFavorite,
}: {
  row: ModelPickerEntry;
  index: number;
  listId: string;
  highlighted: boolean;
  selected: boolean;
  currentSelection: string;
  blocked: boolean;
  details: string;
  starred: boolean;
  isMac: boolean;
  onChoose: () => void;
  onHighlight: () => void;
  onToggleFavorite: () => void;
}) {
  return (
    <li
      role="presentation"
      className="model-picker-row"
      data-highlighted={highlighted ? "true" : undefined}
      data-selected={selected ? "true" : undefined}
    >
      <button
        type="button"
        id={`${listId}-${index}`}
        data-index={index}
        role="option"
        aria-selected={selected}
        title={selected ? currentSelection : undefined}
        disabled={blocked}
        onClick={onChoose}
        onMouseMove={() => {
          if (!highlighted) onHighlight();
        }}
        className="flex min-h-11 min-w-0 flex-1 items-center gap-2 rounded-md py-2 pl-2 pr-1 text-left disabled:cursor-not-allowed disabled:opacity-45"
      >
        <span className="min-w-0 flex-1">
          <span className="block truncate text-[13px] font-medium text-ink-50">
            {row.label}
          </span>
          <span className="mt-0.5 flex items-center gap-1.5 text-xs text-ink-300">
            <ProviderIcon
              provider={row.provider}
              className="h-3 w-3 flex-none"
            />
            <span className="truncate">{details}</span>
          </span>
        </span>
        {selected && (
          <Check
            className="h-3.5 w-3.5 flex-none text-accent-blue"
            aria-hidden="true"
          />
        )}
        {index < SHORTCUT_ROWS && !blocked && (
          <kbd
            className="hidden flex-none rounded border border-line bg-tint-strong px-1.5 py-0.5 font-mono text-[11px] tabular-nums text-ink-300 md:block"
            aria-hidden="true"
          >
            {isMac ? "⌘" : "Ctrl "}
            {index + 1}
          </kbd>
        )}
      </button>
      <button
        type="button"
        onClick={onToggleFavorite}
        aria-pressed={starred}
        aria-label={
          starred
            ? `Remove ${row.label} from favorites`
            : `Add ${row.label} to favorites`
        }
        title={starred ? "Remove from favorites" : "Add to favorites"}
        className={`model-picker-icon-button self-center
                              ${starred ? "text-accent-blue" : "text-ink-400 hover:text-ink-100"}`}
      >
        <Star className={`h-4 w-4 ${starred ? "fill-current" : ""}`} />
      </button>
    </li>
  );
}
