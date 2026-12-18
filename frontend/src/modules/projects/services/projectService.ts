import { projectApi } from "@/modules/projects/transport/projectApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const projectService = {
  create: projectApi.create.bind(projectApi),
  update: projectApi.update.bind(projectApi),
  addAccess: projectApi.addAccess.bind(projectApi),
  applicationCredentials: projectApi.applicationCredentials.bind(projectApi),
  applicationInstallations:
    projectApi.applicationInstallations.bind(projectApi),
  createShare: projectApi.createShare.bind(projectApi),
  deleteSecret: projectApi.deleteSecret.bind(projectApi),
  fetchContainerInfo: projectApi.fetchContainerInfo.bind(projectApi),
  installApplication: projectApi.installApplication.bind(projectApi),
  listAccess: projectApi.listAccess.bind(projectApi),
  listApplications: projectApi.listApplications.bind(projectApi),
  listApps: projectApi.listApps.bind(projectApi),
  listSecrets: projectApi.listSecrets.bind(projectApi),
  listShares: projectApi.listShares.bind(projectApi),
  removeAccess: projectApi.removeAccess.bind(projectApi),
  repairNetwork: projectApi.repairNetwork.bind(projectApi),
  restart: projectApi.restart.bind(projectApi),
  revokeShare: projectApi.revokeShare.bind(projectApi),
  setApplicationPort: projectApi.setApplicationPort.bind(projectApi),
  setContainerLimits: projectApi.setContainerLimits.bind(projectApi),
  setSecret: projectApi.setSecret.bind(projectApi),
  start: projectApi.start.bind(projectApi),
  startApplication: projectApi.startApplication.bind(projectApi),
  stop: projectApi.stop.bind(projectApi),
  stopApplication: projectApi.stopApplication.bind(projectApi),
  uninstallApplication: projectApi.uninstallApplication.bind(projectApi),
};
