import { projectAppsApi } from "@/modules/applications/transport/projectAppsApi.ts";
import { projectApplicationsApi } from "@/modules/applications/transport/projectApplicationsApi.ts";
import { applicationsApi } from "@/modules/applications/transport/applicationsApi.ts";

// The backend operations hooks may use. Hooks call this service, never the
// transport directly; business rules for these calls belong here.
export const applicationsService = {
  developerMode: applicationsApi.developerMode,
  uploadPrivate: applicationsApi.uploadPrivate,
  catalog: applicationsApi.catalog.bind(applicationsApi),
  credentials: applicationsApi.credentials.bind(applicationsApi),
  install: applicationsApi.install.bind(applicationsApi),
  installations: applicationsApi.installations.bind(applicationsApi),
  listGlobal: applicationsApi.listGlobal.bind(applicationsApi),
  applyRelease: applicationsApi.applyRelease.bind(applicationsApi),
  marketplace: applicationsApi.marketplace.bind(applicationsApi),
  packages: applicationsApi.packages.bind(applicationsApi),
  removePackage: applicationsApi.removePackage.bind(applicationsApi),
  setPort: applicationsApi.setPort.bind(applicationsApi),
  start: applicationsApi.start.bind(applicationsApi),
  stop: applicationsApi.stop.bind(applicationsApi),
  uiExtensions: applicationsApi.uiExtensions.bind(applicationsApi),
  uninstall: applicationsApi.uninstall.bind(applicationsApi),
};

export const projectApplicationsService = {
  ...projectAppsApi,
  ...projectApplicationsApi,
};
