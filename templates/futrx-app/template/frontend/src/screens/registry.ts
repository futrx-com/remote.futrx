// Every screen of the app. Those with nav: true are in the menu, in this order.
import type { ScreenComponent } from "../app.tsx";
import { icons, type IconType } from "#core/ui/icons.ts";

export interface ScreenInfo {
  path: string; // Parts such as :id are handed to the screen as params.
  title: string;
  icon: IconType;
  nav?: boolean;
  load: () => Promise<{ default: ScreenComponent }>;
}

export const screens: ScreenInfo[] = [
  { path: "/", title: "Home", icon: icons.House, nav: true, load: () => import("./home.tsx") },
  // futrx:screens
  { path: "/settings", title: "Settings", icon: icons.Settings2, nav: true, load: () => import("./settings.tsx") },
  { path: "/settings/device", title: "This device", icon: icons.Smartphone, load: () => import("./device.tsx") }
];

// Dock order also determines which screen a swipe reveals.
export const tabs = screens.filter((screen) => screen.nav && screen.path !== "/settings").map((screen) => screen.path);
