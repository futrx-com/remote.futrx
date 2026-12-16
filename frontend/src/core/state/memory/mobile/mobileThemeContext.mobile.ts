import { createContext } from "react";
import { palette } from "@/styles/theme";

export const ThemeContext = createContext(palette.dark);
