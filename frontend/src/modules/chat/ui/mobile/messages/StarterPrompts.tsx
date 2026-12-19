import { Clock, Compose, Eye, Search } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import type { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";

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
    <Div className="mx-auto w-full max-w-[26rem] px-5">
      {starters.map((starter) => {
        const Icon = icons[starter.icon];
        return (
          <Button
            key={starter.label}
            onClick={() => onPick(starter.prompt)}
            className="flex flex-row items-center gap-3 border-t border-line-strong px-2 py-2.5 min-h-12"
          >
            <Span className="flex-none text-ink-300">
              <IcoOf as={Icon} className="h-[18px] w-[18px]" />
            </Span>
            <Span>
              <Span className="block text-sm font-medium text-ink-100">
                {starter.label}
              </Span>
              <Span className="mt-0.5 text-xs leading-relaxed text-ink-300">
                {starter.hint}
              </Span>
            </Span>
          </Button>
        );
      })}
    </Div>
  );
}
