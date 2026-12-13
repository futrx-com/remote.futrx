import { textFormatService } from "@/core/services/textFormatService.ts";
import type {
  AccessRecord,
  SecretsRecord,
} from "@/modules/projects/models/project.ts";

function secretsDescription(record: SecretsRecord): string {
  if (record.loading && !record.data) return "Loading project secrets…";
  if (record.error) return "Project secrets could not be loaded.";
  const count = record.data?.length ?? 0;
  return `${count} configured ${textFormatService.plural(count, "secret")}`;
}

function accessDescription(record: AccessRecord): string {
  if (record.loading && !record.data) return "Loading project members…";
  if (record.error) return "Project members could not be loaded.";
  const count = record.data?.length ?? 0;
  return `${count} project ${textFormatService.plural(count, "member")}`;
}

export const projectSettingsPresentation = {
  secretsDescription,
  accessDescription,
};
