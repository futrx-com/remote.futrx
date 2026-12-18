import { createContext } from "react";
import type { UserSettingsContextValue } from "@/modules/settings/models/userSettingsContext";


export const UserSettingsContext =
  createContext<UserSettingsContextValue | null>(null);
