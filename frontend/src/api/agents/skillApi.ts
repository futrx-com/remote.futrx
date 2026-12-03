import { requestJson } from "@/api/apiRequest.ts";
import type { ChatProvider } from "@/models/chat.ts";
import type { RegisteredSkill } from "@/models/skill.ts";
import { API_ROUTES } from "@/config/routes.ts";

export const skillApi = {
  list: (provider: ChatProvider, projectId?: string) => {
    const params = new URLSearchParams({ provider });
    if (projectId) params.set("projectId", projectId);
    return requestJson<RegisteredSkill[]>(
      "GET",
      API_ROUTES.skills(params.toString())
    );
  },
};
