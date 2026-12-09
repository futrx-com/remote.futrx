import { useTurnPresentation } from "@/modules/chat/hooks/useTurnPresentation.ts";
import type { JSX } from "preact";
import type {
  TurnActivityState,
  TurnTally,
} from "@/modules/chat/models/turnInsight.ts";
import { useNow } from "@/core/hooks/useNow.ts";
import {
  AlertCircle,
  Bot,
  Check,
  ChevronDown,
  Edit,
  File,
  MessageSquare,
  Search,
  TerminalIcon,
  Wrench,
} from "@/core/ui/icons.tsx";

const tallyIcons: Record<
  TurnTally["kind"],
  (props: JSX.SVGAttributes<SVGSVGElement>) => JSX.Element
> = {
  edit: Edit,
  command: TerminalIcon,
  read: File,
  search: Search,
  agent: Bot,
  tool: Wrench,
  failed: AlertCircle,
};

/** The head of a running turn: what the agent is doing, and for how long. */
export function LiveRunCard({
  startedAt,
  activity,
  steps,
}: {
  startedAt: number;
  activity: TurnActivityState;
  steps: number;
}) {
  const { turnPresentationService } = useTurnPresentation();
  const now = useNow(true);
  return (
    <div
      class="run-card run-card-live turn-enter"
      data-waiting={activity.waiting ? "true" : "false"}
    >
      <span class="run-orb" aria-hidden="true">
        {activity.waiting && <MessageSquare class="h-3 w-3" />}
      </span>
      <span class="min-w-0 flex-1">
        <span
          dir="auto"
          class="block truncate text-[13.5px] font-medium text-ink-50"
        >
          {activity.label}
        </span>
        {/* The ticking line is hidden from assistive tech, which would
            otherwise announce every second. */}
        <span
          class="block text-[12px] tabular-nums text-ink-400"
          aria-hidden="true"
        >
          Working for {turnPresentationService.duration(now - startedAt)}
          {steps > 0 && ` · ${steps} ${steps === 1 ? "step" : "steps"}`}
        </span>
      </span>
      <span class="sr-only" role="status">
        {activity.label}
      </span>
    </div>
  );
}

/** A finished turn's work log, folded: how long it took and what it did. */
export function WorkedRunCard({
  label,
  tallies,
  open,
  onToggle,
}: {
  label: string;
  tallies: TurnTally[];
  open: boolean;
  onToggle: () => void;
}) {
  return (
    <button
      type="button"
      class="run-card run-card-done turn-header"
      aria-expanded={open}
      onClick={onToggle}
    >
      <span class="run-seal" aria-hidden="true">
        <Check class="h-3 w-3" />
      </span>
      {/* Narrow screens stack the tallies under the duration. */}
      <span class="flex min-w-0 flex-1 flex-col gap-1 sm:flex-row sm:items-center sm:gap-3">
        <span class="flex-none text-[13.5px] font-medium tabular-nums text-ink-100">
          {label}
        </span>
        <span class="flex min-w-0 flex-1 flex-wrap items-center gap-1 sm:justify-end">
          {tallies.map((tally) => {
            const Icon = tallyIcons[tally.kind];
            return (
              <span
                key={tally.kind}
                class="run-tally"
                data-failed={tally.kind === "failed" ? "true" : undefined}
                title={tally.label}
              >
                <Icon class="h-3 w-3 flex-none" aria-hidden="true" />
                <span class="hidden sm:inline">{tally.label}</span>
                <span class="sm:hidden" aria-hidden="true">
                  {tally.count}
                </span>
                <span class="sr-only sm:hidden">{tally.label}</span>
              </span>
            );
          })}
        </span>
      </span>
      <ChevronDown
        class="run-chevron h-4 w-4 flex-none text-ink-400"
        aria-hidden="true"
      />
    </button>
  );
}
