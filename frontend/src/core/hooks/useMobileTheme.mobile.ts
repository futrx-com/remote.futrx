import { useContext } from "react";
import { ThemeContext } from "@/core/state/memory/mobileThemeContext.mobile";

export const MobileThemeProvider = ThemeContext.Provider;

export function useTheme() {
  return useContext(ThemeContext);
}
