import {
  hasNewlines,
  lineSummary,
} from "@/modules/projects/services/web/projectContainerFormat.web.ts";

const projectContainerFormat = { hasNewlines, lineSummary };

export function useProjectContainerFormat() {
  return projectContainerFormat;
}
