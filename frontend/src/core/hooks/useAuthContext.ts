import { useContext } from "preact/hooks";
import { AuthContext } from "@/core/state/memory/AuthContext.ts";
import type { AuthContextValue } from "@/core/models/auth.ts";

/** Reads the Auth state; components use this instead of the context itself. */
export function useAuthContext(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value)
    throw new Error("useAuthContext must be used inside AuthProvider");
  return value;
}
