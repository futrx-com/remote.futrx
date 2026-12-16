import { emailApi } from "@/modules/email/transport/http/web/emailApi.web.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const emailService = {
  get: emailApi.get.bind(emailApi),
  remove: emailApi.remove.bind(emailApi),
  save: emailApi.save.bind(emailApi),
  sendTest: emailApi.sendTest.bind(emailApi),
};
