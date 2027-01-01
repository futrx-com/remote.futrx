import { textFormatService } from "@/core/services/textFormatService.ts";
import type {
  AccessRecord,
  SecretsRecord,
} from "@/modules/projects/models/project.ts";
import { SECRET_PROTOCOLS } from "@/modules/projects/constants/secretProtocols.ts";
import type {
  ProtectedSecret,
  ProtectedSecretsRecord,
} from "@/modules/projects/models/protectedSecret.ts";

function secretsDescription(record: SecretsRecord): string {
  if (record.loading && !record.data) return "Loading variables…";
  if (record.error) return "Variables could not be loaded.";
  const count = record.data?.length ?? 0;
  return `Agents can read these · ${count} ${textFormatService.plural(count, "variable")}`;
}

function protectedSecretsDescription(record: ProtectedSecretsRecord): string {
  if (record.data) {
    const count = record.data.length;
    return `Protected from agents · ${count} ${textFormatService.plural(count, "secret")}`;
  }
  if (record.error) return "Secrets could not be loaded.";
  return "Loading secrets…";
}

/** Summarize the saved destination, without ever showing a secret value. */
function secretDestination(secret: ProtectedSecret): string {
  if (!secret.protocol || secret.protocol === "http")
    return secret.baseUrl ?? "";
  const protocol = SECRET_PROTOCOLS.find(
    (item) => item.value === secret.protocol,
  );
  const target =
    secret.protocol === "email"
      ? `${secret.host} (SMTP ${secret.smtpPort}, IMAP ${secret.port})`
      : `${secret.host}:${secret.port}`;
  return [
    protocol?.label ?? secret.protocol,
    target,
    secret.database,
    secret.username,
    secret.appId,
  ]
    .filter(Boolean)
    .join(" · ");
}

function accessDescription(record: AccessRecord): string {
  if (record.loading && !record.data) return "Loading project members…";
  if (record.error) return "Project members could not be loaded.";
  const count = record.data?.length ?? 0;
  return `${count} project ${textFormatService.plural(count, "member")}`;
}

export const projectSettingsPresentation = {
  secretsDescription,
  protectedSecretsDescription,
  secretDestination,
  accessDescription,
};
