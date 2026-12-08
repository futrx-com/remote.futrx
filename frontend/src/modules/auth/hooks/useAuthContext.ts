import { useContext } from "preact/hooks";
import { AuthContext } from "@/modules/auth/state/memory/AuthContext.tsx";
import type { AuthContextValue } from "@/modules/auth/state/memory/AuthContext.tsx";

/** Reads the Auth state; components use this instead of the context itself. */
export function useAuthContext(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error("useAuthContext must be used inside AuthProvider");
  return value;
}
