// Remembered drawer widths, one stored entry per drawer.
import { browserStorageService } from "@/core/state/persistent/browserStorageService";

export const extensionDrawerWidthKey = (drawerId: string) =>
  `remote.futrx.extensionDrawerWidth.${drawerId}`;

export function readExtensionDrawerWidth(drawerId: string): string | null {
  return browserStorageService.readString(extensionDrawerWidthKey(drawerId));
}

export function writeExtensionDrawerWidth(
  drawerId: string,
  width: number,
): void {
  browserStorageService.writeString(
    extensionDrawerWidthKey(drawerId),
    String(width),
  );
}
