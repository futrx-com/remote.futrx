import { providerDisplayLabel } from "@/modules/chat/constants/chat.ts";
import type { HandoffCompaction } from "@/modules/chat/models/chat.ts";
import { useState } from "preact/hooks";
import { LiveRunCard } from "@/modules/chat/ui/web/messages/RunCard.web.tsx";

/** The run card for a turn that has nothing on screen to show yet. */
export function TurnActivity({
  startedAt,
  handoff,
}: {
  /** When the prompt was sent; falls back to when this card appeared. */
  startedAt?: number;
  handoff: HandoffCompaction | null;
}) {
  const [mountedAt] = useState(() => Date.now());
  const activity = handoff
    ? {
        label:
          providerDisplayLabel(handoff.from) +
          " is compacting context for " +
          (handoff.from === handoff.to
            ? "the handoff"
            : providerDisplayLabel(handoff.to)) +
          "…",
        waiting: false,
      }
    : { label: "Thinking", waiting: false };
  return (
    <LiveRunCard
      startedAt={startedAt || mountedAt}
      activity={activity}
      steps={0}
    />
  );
}
