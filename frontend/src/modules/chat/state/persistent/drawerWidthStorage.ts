// Remembered drawer widths, one localStorage entry per drawer.

export const extensionDrawerWidthKey = (drawerId: string) =>
  `remote.futrx.extensionDrawerWidth.${drawerId}`;

export function readExtensionDrawerWidth(drawerId: string): string | null {
  return window.localStorage.getItem(extensionDrawerWidthKey(drawerId));
}

export function writeExtensionDrawerWidth(
  drawerId: string,
  width: number,
): void {
  window.localStorage.setItem(extensionDrawerWidthKey(drawerId), String(width));
}
