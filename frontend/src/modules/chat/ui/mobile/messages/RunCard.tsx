import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation.ts";
import type {
  TurnActivityState,
  TurnTally,
} from "@/modules/chat/models/turnInsight.ts";
import { useNow } from "@/core/hooks/useNow.ts";
import { ChevronDown, Loader, MessageSquare } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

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
  return (
    <Div className="">
      {onToggle ? (
        <Button
          className={disclosureClass}
          accessibilityState={{ expanded: open }}
          onClick={onToggle}
        >
          {activity.waiting ? (
            <IcoOf
              as={MessageSquare}
              className="mt-0.5 h-4 w-4 flex-none text-accent-yellow"
            />
          ) : (
            <Div className="animate-spin">
              <IcoOf
                as={Loader}
                className="mt-0.5 h-4 w-4 flex-none text-accent-blue"
              />
            </Div>
          )}
          <Span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
            <Span className="min-w-0 font-medium text-ink-100">
              {activity.label}
            </Span>
            {/* Keep the ticking duration out of live announcements. */}
            <Span className="text-xs tabular-nums text-ink-300">
              {turnPresentationService.duration(now - startedAt)}
              {steps > 0 && ` · ${steps} ${steps === 1 ? "step" : "steps"}`}
            </Span>
          </Span>
          <IcoOf
            as={ChevronDown}
            className={`h-3.5 w-3.5 flex-none ${open ? "rotate-180" : ""}`}
          />
        </Button>
      ) : (
        <Div className="flex items-center gap-2 py-1 text-[13px] leading-5">
          {activity.waiting ? (
            <IcoOf
              as={MessageSquare}
              className="mt-0.5 h-4 w-4 flex-none text-accent-yellow"
            />
          ) : (
            <Div className="animate-spin">
              <IcoOf
                as={Loader}
                className="mt-0.5 h-4 w-4 flex-none text-accent-blue"
              />
            </Div>
          )}
          <Span className="flex min-w-0 flex-wrap items-baseline gap-x-2">
            <Span className="min-w-0 font-medium text-ink-100">
              {activity.label}
            </Span>
            {/* Keep the ticking duration out of live announcements. */}
            <Span className="text-xs tabular-nums text-ink-300">
              {turnPresentationService.duration(now - startedAt)}
              {steps > 0 && ` · ${steps} ${steps === 1 ? "step" : "steps"}`}
            </Span>
          </Span>
          {onToggle && (
            <IcoOf
              as={ChevronDown}
              className={`h-3.5 w-3.5 flex-none ${open ? "rotate-180" : ""}`}
            />
          )}
        </Div>
      )}
      <Span className="sr-only" accessibilityRole="summary">
        {activity.label}
      </Span>
    </Div>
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
    <Button
      className={`${disclosureClass} w-full flex-wrap justify-between gap-y-0 border-b border-transparent py-2 aria-expanded:border-[var(--line)]`}
      accessibilityState={{ expanded: open }}
      onClick={onToggle}
    >
      <Span className="inline-flex items-center gap-1.5 tabular-nums">
        {label}
        <IcoOf
          as={ChevronDown}
          className={`h-3.5 w-3.5 flex-none ${open ? "rotate-180" : ""}`}
        />
      </Span>
      <Span className="flex flex-wrap items-baseline gap-x-3 text-xs tabular-nums">
        {tallies.length > 0 && (
          <Span>{tallies.map((tally) => tally.label).join(" · ")}</Span>
        )}
        {completedAt && (
          <time className="" dateTime={completedAt.toISOString()}>
            {completionTimeFormat.format(completedAt)}
          </time>
        )}
      </Span>
    </Button>
  );
}
