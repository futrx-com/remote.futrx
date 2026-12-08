// Remembered drawer widths, one localStorage entry per drawer.

const browserWidthKey = "remote.futrx.browserDrawerWidth";

export const extensionDrawerWidthKey = (drawerId: string) =>
  `remote.futrx.extensionDrawerWidth.${drawerId}`;

export function readBrowserDrawerWidth(): string | null {
  return window.localStorage.getItem(browserWidthKey);
}

export function writeBrowserDrawerWidth(width: number): void {
  window.localStorage.setItem(browserWidthKey, String(width));
}

export function readExtensionDrawerWidth(drawerId: string): string | null {
  return window.localStorage.getItem(extensionDrawerWidthKey(drawerId));
}

export function writeExtensionDrawerWidth(
  drawerId: string,
  width: number,
): void {
  window.localStorage.setItem(extensionDrawerWidthKey(drawerId), String(width));
}
