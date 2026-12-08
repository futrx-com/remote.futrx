import { useEffect, useState } from "preact/hooks";
import {
  readBrowserDrawerWidth,
  readExtensionDrawerWidth,
  writeBrowserDrawerWidth,
  writeExtensionDrawerWidth,
} from "@/modules/chat/state/persistent/drawerWidthStorage.ts";

/**
 * The browser drawer's width, remembered across reloads. `initial` turns
 * whatever is stored (read lazily, so a server render never touches storage)
 * into a starting width.
 */
export function useBrowserDrawerWidth(
  initial: (readStored: () => string | null) => number,
) {
  const [width, setWidth] = useState(() => initial(readBrowserDrawerWidth));
  useEffect(() => {
    writeBrowserDrawerWidth(width);
  }, [width]);
  return [width, setWidth] as const;
}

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
