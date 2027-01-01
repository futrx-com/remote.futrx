import { STORAGE_KEYS } from "@/core/constants/storageKeys.ts";
import { browserStorageService } from "@/core/state/persistent/browserStorageService";
import { TEXT_SCALES } from "@/modules/settings/constants/settings.ts";
import type { TextSize } from "@/modules/settings/models/settings.ts";

/**
 * The text size of this device. It is kept here rather than on the server
 * because a comfortable size depends on the screen. The build multiplies every
 * font size by --text-scale (see config/web/postcss.config.cjs), and the script
 * in index.html sets it before the first paint.
 */
class TextSizeState {
  remembered(): TextSize {
    const stored = browserStorageService.readString(STORAGE_KEYS.textSize);
    return stored && Object.hasOwn(TEXT_SCALES, stored)
      ? (stored as TextSize)
      : "default";
  }

  choose(size: TextSize): void {
    browserStorageService.writeString(STORAGE_KEYS.textSize, size);
    document.documentElement.style.setProperty(
      "--text-scale",
      String(TEXT_SCALES[size]),
    );
  }
}

export const textSizeState = new TextSizeState();
