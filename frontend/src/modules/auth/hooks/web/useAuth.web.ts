import { useCallback, useEffect, useMemo, useState } from "preact/hooks";
import { fetchAuthSession } from "@/modules/auth/services/web/authService.web.ts";
import { UNAUTHENTICATED_SESSION } from "@/modules/auth/constants/auth.ts";
import type { AuthState } from "@/modules/auth/models/session.ts";

const initial: Omit<AuthState, "refresh"> = {
  ...UNAUTHENTICATED_SESSION,
  loading: true,
};

export function useAuth(): AuthState {
  ////////////////
  // Local State
  ////////////////
  const [state, setState] = useState<Omit<AuthState, "refresh">>(initial);

  ////////////////
  // Handlers
  ////////////////
  const refresh = useCallback(async () => {
    const session = await fetchAuthSession();
    setState({ ...session, loading: false });
  }, []);

  ////////////////
  // Effects
  ////////////////
  useEffect(() => {
    void refresh();
  }, [refresh]);

  return useMemo(() => ({ ...state, refresh }), [state, refresh]);
}
