import {
  hasNewlines,
  lineSummary,
} from "@/modules/projects/services/projectContainerFormat.ts";

const projectContainerFormat = { hasNewlines, lineSummary };

export function useProjectContainerFormat() {
  return projectContainerFormat;
}
