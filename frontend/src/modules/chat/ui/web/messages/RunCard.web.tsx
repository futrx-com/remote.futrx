import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation.ts";
import type {
  TurnActivityState,
  TurnTally,
} from "@/modules/chat/models/turnInsight.ts";
import { useNow } from "@/core/hooks/useNow.ts";
import {
  ChevronDown,
  Loader,
  MessageSquare,
} from "@/core/ui/web/icons.web.tsx";

const disclosureClass =
  "inline-flex min-h-11 max-w-full items-center gap-2 rounded-md text-start text-[13px] leading-5 text-ink-300 hover:text-ink-100 focus-visible:outline focus-visible:outline-2 focus-visible:outline-accent-blue";

/** The head of a running turn: what the agent is doing, and for how long. */
export function LiveRunCard({
  startedAt,
  activity,
  steps,
  open,
  onToggle,
}: {
  startedAt: number;
  activity: TurnActivityState;
  steps: number;
  open?: boolean;
  onToggle?: () => void;
}) {
  const { turnPresentationService } = useTurnPresentation();
  const now = useNow(true);
  const Header = onToggle ? "button" : "div";
  return (
    <div className="turn-enter">
      <Header
        type={onToggle ? "button" : undefined}
        className={
          onToggle
            ? disclosureClass
            : "flex items-center gap-2 py-1 text-[13px] leading-5"
        }
        aria-expanded={onToggle ? open : undefined}
        onClick={onToggle}
      >
        {activity.waiting ? (
          <MessageSquare
            className="mt-0.5 h-4 w-4 flex-none text-accent-yellow"
            aria-hidden="true"
          />
        ) : (
          <Loader
            className="mt-0.5 h-4 w-4 flex-none text-accent-blue motion-safe:animate-spin"
            aria-hidden="true"
          />
        )}
        <span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
          <span
            dir="auto"
            className="min-w-0 break-words font-medium text-ink-100"
          >
            {activity.label}
          </span>
          {/* Keep the ticking duration out of live announcements. */}
          <span
            className="text-xs tabular-nums text-ink-300"
            aria-hidden="true"
          >
            {turnPresentationService.duration(now - startedAt)}
            {steps > 0 && ` · ${steps} ${steps === 1 ? "step" : "steps"}`}
          </span>
        </span>
        {onToggle && (
          <ChevronDown
            className="run-chevron h-3.5 w-3.5 flex-none"
            aria-hidden="true"
          />
        )}
      </Header>
      <span className="sr-only" role="status">
        {activity.label}
      </span>
    </div>
  );
}

const completionTimeFormat = new Intl.DateTimeFormat(undefined, {
  month: "short",
  day: "numeric",
  hour: "numeric",
  minute: "2-digit",
});

/** A finished turn's work log, folded: how long it took and what it did. */
export function WorkedRunCard({
  label,
  tallies,
  endedAt,
  open,
  onToggle,
}: {
  label: string;
  tallies: TurnTally[];
  endedAt?: number;
  open: boolean;
  onToggle: () => void;
}) {
  const completedAt = endedAt ? new Date(endedAt) : undefined;
  return (
    <button
      type="button"
      className={`${disclosureClass} w-full flex-wrap justify-between gap-y-0 border-b border-transparent py-2 aria-expanded:border-[var(--line)]`}
      aria-expanded={open}
      onClick={onToggle}
    >
      <span className="inline-flex items-center gap-1.5 tabular-nums">
        {label}
        <ChevronDown
          className="run-chevron h-3.5 w-3.5 flex-none"
          aria-hidden="true"
        />
      </span>
      <span className="flex flex-wrap items-baseline gap-x-3 text-xs tabular-nums">
        {tallies.length > 0 && (
          <span>{tallies.map((tally) => tally.label).join(" · ")}</span>
        )}
        {completedAt && (
          <time
            className="whitespace-nowrap"
            dateTime={completedAt.toISOString()}
          >
            {completionTimeFormat.format(completedAt)}
          </time>
        )}
      </span>
    </button>
  );
}
