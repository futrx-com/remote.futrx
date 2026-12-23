import { useContext } from "react";
import {
  AuthContext,
  type AuthContextValue,
} from "@/modules/auth/state/AuthContext.ts";

/** Reads the Auth state; components use this instead of the context itself. */
export function useAuthContext(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value)
    throw new Error("useAuthContext must be used inside AuthProvider");
  return value;
}
