// What kind of device and window this is.
export const framed = window.top !== window;
export const iPhone = /iPhone|iPad|iPod/.test(navigator.userAgent) || (navigator.platform === "MacIntel" && navigator.maxTouchPoints > 1);
export const installed = window.matchMedia("(display-mode: standalone), (display-mode: window-controls-overlay)").matches || (navigator as { standalone?: boolean }).standalone === true;
export const hasMouse = () => window.matchMedia("(hover: hover) and (pointer: fine)").matches;

// Browsers throw this when the user closes the window they opened themselves. It is not a problem.
export const wasCancelled = (error: unknown) => error instanceof DOMException && error.name === "AbortError";
