import { ChevronDown } from "../../primitives/icons";

export function JumpToLatestButton({ onClick }: { onClick: () => void }) {
  return (
    <button
      type="button"
      onClick={onClick}
      class="menu-pop pressable absolute bottom-3 left-1/2 z-10 -ml-[4.25rem] inline-flex h-8 w-[8.5rem] items-center justify-center gap-1.5 rounded-full
             border border-line-strong bg-raised text-[12.5px] font-medium text-ink-100 shadow-pop hover:text-ink-50"
      aria-label="Jump to latest message"
    >
      <ChevronDown class="h-3.5 w-3.5" aria-hidden="true" />
      Scroll to end
    </button>
  );
}
