import { Clock, Compose, Eye, Search } from "@/core/ui/web/icons.web.tsx";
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
    <div className="turn-enter mx-auto starter-grid">
      {starters.map((starter) => {
        const Icon = icons[starter.icon];
        return (
          <button
            key={starter.label}
            type="button"
            onClick={() => onPick(starter.prompt)}
            className="starter-prompt pressable"
            data-kind={starter.icon}
          >
            <span className="starter-icon">
              <Icon className="h-[18px] w-[18px]" />
            </span>
            <span>
              <span className="block text-sm font-medium text-ink-100">
                {starter.label}
              </span>
              <span className="starter-hint">{starter.hint}</span>
            </span>
          </button>
        );
      })}
    </div>
  );
}
