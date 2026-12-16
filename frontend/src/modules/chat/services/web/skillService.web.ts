import { skillApi } from "@/modules/chat/transport/http/web/skillApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const skillService = {
  list: skillApi.list.bind(skillApi),
};
