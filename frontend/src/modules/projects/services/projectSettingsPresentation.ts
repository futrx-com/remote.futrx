import { textFormatService } from "@/core/services/textFormatService.ts";
import type {
  AccessRecord,
  SecretsRecord,
} from "@/modules/projects/models/project.ts";
import type { ProtectedSecretsRecord } from "@/modules/projects/models/protectedSecret.ts";
import {
  PROTECTED_SECRET_EVERYTHING_RULE,
  PROTECTED_SECRET_VIEW_ONLY_RULE,
} from "@/modules/projects/constants/protectedSecret.ts";

function secretsDescription(record: SecretsRecord): string {
  if (record.loading && !record.data) return "Loading project secrets…";
  if (record.error) return "Project secrets could not be loaded.";
  const count = record.data?.length ?? 0;
  return `${count} configured ${textFormatService.plural(count, "secret")}`;
}

function protectedSecretsDescription(record: ProtectedSecretsRecord): string {
  if (record.data) {
    const count = record.data.length;
    return `${count} protected ${textFormatService.plural(count, "secret")}`;
  }
  if (record.error) return "Protected secrets could not be loaded.";
  return "Loading protected secrets…";
}

/** What agents may do with a protected secret, short enough for a list row. */
function allowedRequestsSummary(rules: string[]): string {
  if (rules.length === 0) return "Nothing";
  if (rules.includes(PROTECTED_SECRET_EVERYTHING_RULE)) return "Everything";
  if (rules.every((rule) => rule === PROTECTED_SECRET_VIEW_ONLY_RULE)) {
    return "View only";
  }
  const shown = rules.slice(0, 2).map(ruleSummary).join(", ");
  return rules.length > 2 ? `${shown} and ${rules.length - 2} more` : shown;
}

function ruleSummary(rule: string): string {
  const [method, path = ""] = rule.split(/\s+/);
  const repository = path.replace(/^\//, "");
  if (method === "PUSH") return `Git pull and push for ${repository}`;
  if (method === "FETCH") return `Git pull for ${repository}`;
  return rule;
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
  allowedRequestsSummary,
  accessDescription,
};
