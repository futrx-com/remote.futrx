import { projectService } from "@/modules/projects/services/projectService.ts";

const operations = {
  create: projectService.create,
  delete: projectService.delete,
  reorder: projectService.reorder,
};

export function useProjectOperations() {
  return operations;
}
