import { useState } from "react";
import { Animated, View } from "react-native";
import { Clock, Compose, Eye, Search } from "@/core/ui/mobile/icons.tsx";
import { IcoOf } from "@/core/ui/mobile/Ico";
import type { THREAD_STARTER_SETS } from "@/modules/chat/constants/chat.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { useTurnEnter } from "@/modules/chat/hooks/useTurnEnter";

type Starter = (typeof THREAD_STARTER_SETS)[number][number];

const icons = { draft: Compose, review: Eye, research: Search, plan: Clock };

/** Two columns from this container width, one below it, as on web. */
const TWO_COLUMNS = 590;
const GAP = 24;

/** Ways into an empty thread. A starter fills the composer; nothing is sent
 *  until the user sends it. */
export function StarterPrompts({
  starters,
  onPick,
}: {
  starters: readonly Starter[];
  onPick: (prompt: string) => void;
}) {
  const [width, setWidth] = useState(0);
  const enter = useTurnEnter();
  const wide = width >= TWO_COLUMNS;
  // The grid is 43rem wide at most, or 26rem in one column, less its padding.
  const inner = Math.min(width, wide ? 688 : 416) - 40;
  return (
    <View onLayout={(event) => setWidth(event.nativeEvent.layout.width)}>
      <Animated.View
        style={[
          {
            alignSelf: "center",
            width: Math.min(width, wide ? 688 : 416),
            flexDirection: "row",
            flexWrap: "wrap",
            paddingHorizontal: 20,
            columnGap: wide ? GAP : 0,
          },
          enter,
        ]}
      >
        {starters.map((starter) => {
          const Icon = icons[starter.icon];
          return (
            <Button
              key={starter.label}
              onClick={() => onPick(starter.prompt)}
              className={`flex flex-row items-center gap-3 border-t border-line-strong px-2 ${wide ? "py-4" : "min-h-12 py-2.5"}`}
              style={{ width: wide ? (inner - GAP) / 2 : inner }}
            >
              <Span className="flex-none text-ink-300">
                <IcoOf as={Icon} className="h-[18px] w-[18px]" />
              </Span>
              <Div className="min-w-0 flex-1">
                <Span className="block text-sm font-medium text-ink-100">
                  {starter.label}
                </Span>
                {wide && (
                  <Span className="mt-0.5 block text-xs leading-relaxed text-ink-300">
                    {starter.hint}
                  </Span>
                )}
              </Div>
            </Button>
          );
        })}
      </Animated.View>
    </View>
  );
}
