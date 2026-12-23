import { ChevronLeft, ChevronRight } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div } from "@/core/ui/mobile/Dom";

export function QuestionPager({
  page,
  total,
  canAdvance,
  onPageChange,
  onSubmit,
}: {
  page: number;
  total: number;
  canAdvance: boolean;
  onPageChange: (page: number) => void;
  onSubmit: () => void;
}) {
  const isLast = page === total - 1;

  return (
    <Div className="flex items-center justify-between pt-1">
      <Button
        onClick={() => onPageChange(Math.max(0, page - 1))}
        disabled={page === 0}
        className="flex items-center gap-1 text-sm px-3 h-10 rounded-md text-ink-200"
      >
        <IcoOf as={ChevronLeft} className="w-3.5 h-3.5" /> Back
      </Button>
      {isLast ? (
        <Button
          onClick={onSubmit}
          disabled={!canAdvance}
          className="flex items-center gap-1.5 bg-accent-blue h-10 text-on-accent text-sm font-medium px-3.5 rounded-control"
        >
          Send answer <IcoOf as={ChevronRight} className="w-3.5 h-3.5" />
        </Button>
      ) : (
        <Button
          onClick={() => onPageChange(Math.min(total - 1, page + 1))}
          disabled={!canAdvance}
          className="flex items-center gap-1.5 bg-accent-blue/90 h-10 text-on-accent text-sm font-medium px-3.5 rounded-control"
        >
          Next <IcoOf as={ChevronRight} className="w-3.5 h-3.5" />
        </Button>
      )}
    </Div>
  );
}
