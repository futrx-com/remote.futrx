import { ArrowDown } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

export function JumpToLatestButton({
  running,
  onClick,
}: {
  running: boolean;
  onClick: () => void;
}) {
  return (
    <Div className="absolute bottom-3 left-1/2 z-10 flex -translate-x-1/2">
      <Button
        onClick={onClick}
        className={`menu-pop inline-flex h-8 items-center justify-center rounded-full border border-line-strong bg-surface text-ink-50 shadow-sm ${running ? "w-10 gap-1" : "w-8"}`}
        label="Scroll to end"
      >
        {running ? (
          [0, 1, 2].map((index) => (
            <Span
              key={index}
              className="jump-dot size-1 rounded-full bg-current"
            />
          ))
        ) : (
          <IcoOf as={ArrowDown} className="size-5" />
        )}
      </Button>
    </Div>
  );
}
