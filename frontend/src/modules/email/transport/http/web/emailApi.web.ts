import { API_ROUTES } from "@/core/constants/routes.ts";
import { requestJson } from "@/core/transport/http/web/apiRequest.web.ts";
import type {
  SaveSMTPSettingsRequest,
  SMTPSettings,
} from "@/modules/email/models/web/api/smtpSettings.web.ts";
import type { EmailSettingsGateway } from "@/modules/email/models/web/outbound/emailSettingsGateway.web.ts";

export const emailApi: EmailSettingsGateway = {
  get: () => requestJson<SMTPSettings>("GET", API_ROUTES.email.settings),
  save: (request: SaveSMTPSettingsRequest) =>
    requestJson<SMTPSettings>("PUT", API_ROUTES.email.settings, request),
  remove: () => requestJson<void>("DELETE", API_ROUTES.email.settings),
  sendTest: (to: string) =>
    requestJson<{ sent: boolean }>("POST", API_ROUTES.email.test, { to }),
};
