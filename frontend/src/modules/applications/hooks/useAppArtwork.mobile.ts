import { useEffect, useState } from "react";
import {
  appArtworkService,
  type AppArtwork,
} from "@/modules/applications/services/appArtworkService";

/** An application's artwork, or undefined while it loads or when it fails. */
export function useAppArtwork(path: string) {
  const [artwork, setArtwork] = useState<AppArtwork>();
  useEffect(() => {
    let active = true;
    appArtworkService
      .load(path)
      .then((loaded) => {
        if (active) setArtwork(loaded);
      })
      .catch(() => {
        if (active) setArtwork(undefined);
      });
    return () => {
      active = false;
    };
  }, [path]);
  return { artwork, clear: () => setArtwork(undefined) };
}
