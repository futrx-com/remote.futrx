import { useState } from "preact/hooks";
import { LiveRunCard } from "./RunCard";

/** The run card for a turn that has nothing on screen to show yet. */
export function TurnActivity({ startedAt }: {
  /** When the prompt was sent; falls back to when this card appeared. */
  startedAt?: number;
}) {
  const [mountedAt] = useState(() => Date.now());
  return <LiveRunCard startedAt={startedAt || mountedAt} activity={{ label: "Thinking", waiting: false }} steps={0} />;
}
