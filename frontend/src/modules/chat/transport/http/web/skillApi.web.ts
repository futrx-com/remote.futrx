import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type { ChatProvider } from "@/modules/chat/models/chat.ts";
import type { RegisteredSkill } from "@/modules/chat/models/web/skill.web.ts";
import { API_ROUTES } from "@/core/constants/routes.ts";

export const skillApi = {
  list: (provider: ChatProvider, projectId?: string) => {
    const params = new URLSearchParams({ provider });
    if (projectId) params.set("projectId", projectId);
    return requestJson<RegisteredSkill[]>(
      "GET",
      API_ROUTES.skills(params.toString()),
    );
  },
};
