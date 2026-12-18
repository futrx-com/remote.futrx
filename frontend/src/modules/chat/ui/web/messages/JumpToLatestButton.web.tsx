import { ArrowDown } from "@/core/ui/web/icons.web.tsx";

export function JumpToLatestButton({
  running,
  onClick,
}: {
  running: boolean;
  onClick: () => void;
}) {
  return (
    <div className="absolute bottom-3 left-1/2 z-10 flex -translate-x-1/2">
      <button
        type="button"
        onClick={onClick}
        className={`menu-pop pressable inline-flex h-8 items-center justify-center rounded-full border border-line-strong bg-surface text-ink-50 shadow-sm hover:bg-raised ${running ? "w-10 gap-1" : "w-8"}`}
        aria-label="Scroll to end"
        title="Scroll to end"
      >
        {running ? (
          [0, 1, 2].map((index) => (
            <span
              key={index}
              aria-hidden="true"
              className="jump-dot size-1 rounded-full bg-current"
              style={{ animationDelay: `${index * 120}ms` }}
            />
          ))
        ) : (
          <ArrowDown className="size-5" aria-hidden="true" />
        )}
      </button>
    </div>
  );
}
