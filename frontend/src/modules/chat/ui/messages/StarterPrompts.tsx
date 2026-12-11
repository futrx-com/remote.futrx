import { Clock, Compose, Eye, Search } from "@/core/ui/icons.tsx";
import type { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat.ts";

type Starter = (typeof THREAD_STARTER_SETS)[number][number];

const icons = { draft: Compose, review: Eye, research: Search, plan: Clock };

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
    <div class="turn-enter mx-auto flex w-full max-w-[54rem] flex-wrap justify-center gap-x-2 gap-y-1 px-3 pt-1">
      {starters.map((starter) => {
        const Icon = icons[starter.icon];
        return (
          <button
            key={starter.label}
            type="button"
            onClick={() => onPick(starter.prompt)}
            class="starter-prompt pressable"
          >
            <Icon class="h-4 w-4 flex-none text-accent-blue" />
            <span>{starter.label}</span>
          </button>
        );
      })}
    </div>
  );
}
