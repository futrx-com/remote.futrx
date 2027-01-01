import { useState } from "react";
import type { TextSize } from "@/modules/settings/models/settings.ts";
import { textSizeState } from "@/modules/settings/state/textSizeState.web.ts";

/** This device's text size, and how to change it. */
export function useTextSize() {
  const [textSize, setTextSize] = useState(() => textSizeState.remembered());

  function chooseTextSize(size: TextSize) {
    textSizeState.choose(size);
    setTextSize(size);
  }

  return { textSize, chooseTextSize };
}
