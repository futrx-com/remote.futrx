import { useEffect, useState } from "preact/hooks";
import {
  readExtensionDrawerWidth,
  writeExtensionDrawerWidth,
} from "@/modules/chat/state/persistent/web/drawerWidthStorage.web.ts";

/** An application drawer's width, remembered per drawer across reloads. */
export function useExtensionDrawerWidth(
  drawerId: string,
  initial: (stored: string | null) => number,
) {
  const [width, setWidth] = useState(() =>
    initial(readExtensionDrawerWidth(drawerId)),
  );
  useEffect(() => {
    writeExtensionDrawerWidth(drawerId, width);
  }, [drawerId, width]);
  return [width, setWidth] as const;
}
