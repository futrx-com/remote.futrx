import { projectApi } from "@/modules/projects/transport/projectApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const projectService = {
  delete: projectApi.delete,
  reorder: projectApi.reorder,
  create: projectApi.create.bind(projectApi),
  update: projectApi.update.bind(projectApi),
  addAccess: projectApi.addAccess.bind(projectApi),
  createShare: projectApi.createShare.bind(projectApi),
  deleteProtectedSecret: projectApi.deleteProtectedSecret.bind(projectApi),
  dismissVariableReview: projectApi.dismissVariableReview.bind(projectApi),
  deleteSecret: projectApi.deleteSecret.bind(projectApi),
  fetchContainerInfo: projectApi.fetchContainerInfo.bind(projectApi),
  listAccess: projectApi.listAccess.bind(projectApi),
  listProtectedSecrets: projectApi.listProtectedSecrets.bind(projectApi),
  listVariableReviewProjects:
    projectApi.listVariableReviewProjects.bind(projectApi),
  listSecrets: projectApi.listSecrets.bind(projectApi),
  listShares: projectApi.listShares.bind(projectApi),
  removeAccess: projectApi.removeAccess.bind(projectApi),
  repairNetwork: projectApi.repairNetwork.bind(projectApi),
  restart: projectApi.restart.bind(projectApi),
  revokeShare: projectApi.revokeShare.bind(projectApi),
  setContainerLimits: projectApi.setContainerLimits.bind(projectApi),
  setProtectedSecret: projectApi.setProtectedSecret.bind(projectApi),
  setSecret: projectApi.setSecret.bind(projectApi),
  start: projectApi.start.bind(projectApi),
  stop: projectApi.stop.bind(projectApi),
};
