import { createContext } from "preact";
import type { AuthContextValue } from "@/core/models/auth.ts";

export const AuthContext = createContext<AuthContextValue | null>(null);
