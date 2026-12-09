import type { JSX } from "preact";
import type { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat.ts";
import { Clock, Compose, Eye, Search } from "@/core/ui/icons.tsx";

type Starter = (typeof THREAD_STARTER_SETS)[number][number];

const icons: Record<
  Starter["icon"],
  (props: JSX.SVGAttributes<SVGSVGElement>) => JSX.Element
> = {
  review: Eye,
  research: Search,
  plan: Clock,
  draft: Compose,
};

/** Ways into an empty thread. A starter fills the composer; nothing is sent
 *  until the user sends it. */
export function StarterPrompts({
  starters,
  onPick,
}: {
  starters: readonly Starter[];
  onPick: (prompt: string) => void;
}) {
  return (
    <div class="turn-enter mx-auto grid w-full max-w-[54rem] grid-cols-2 gap-2 px-3 pt-1">
      {starters.map((starter) => {
        const Icon = icons[starter.icon];
        return (
          <button
            key={starter.label}
            type="button"
            onClick={() => onPick(starter.prompt)}
            class="starter-card pressable"
          >
            <Icon
              class="mt-0.5 h-4 w-4 flex-none text-accent-blue"
              aria-hidden="true"
            />
            <span class="min-w-0">
              <span class="block text-[13px] font-medium text-ink-100">
                {starter.label}
              </span>
              <span class="mt-0.5 hidden text-[12px] leading-snug text-ink-400 sm:block">
                {starter.hint}
              </span>
            </span>
          </button>
        );
      })}
    </div>
  );
}
