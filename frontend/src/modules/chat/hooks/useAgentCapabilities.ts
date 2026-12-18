import { useAuthContext } from "@/modules/auth/hooks/useAuthContext.ts";
import { useCapabilityCatalog } from "@/modules/chat/hooks/useCapabilityCatalog.ts";

export function useAgentCapabilities(projectId?: string) {
  const { auth } = useAuthContext();
  return useCapabilityCatalog(
    auth.email || auth.adminEmail || "anonymous",
    projectId,
  );
}
