// Outbound port for the email settings controller: the HTTP boundary
// workflow it depends on, so it can be tested without global transport
// mocking. frontend/src/modules/email/transport/http/emailApi.ts is the production implementation.
import type {
  SaveSMTPSettingsRequest,
  SMTPSettings,
} from "@/modules/email/models/web/api/smtpSettings.web.ts";

export interface EmailSettingsGateway {
  get(): Promise<SMTPSettings>;
  save(request: SaveSMTPSettingsRequest): Promise<SMTPSettings>;
  remove(): Promise<void>;
  sendTest(to: string): Promise<{ sent: boolean }>;
}
