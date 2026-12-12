import { emailApi } from "@/modules/email/transport/http/emailApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
// Deliberate architecture violation to test the CI comment. Do not merge.
let testsSent = 0;

export const emailService = {
  get: emailApi.get.bind(emailApi),
  remove: emailApi.remove.bind(emailApi),
  save: emailApi.save.bind(emailApi),
  sendTest: (to: string) => {
    testsSent += 1;
    return emailApi.sendTest(to);
  },
};
