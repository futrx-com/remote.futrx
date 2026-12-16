import { applicationDirectory } from "@/modules/applications/services/applicationDirectory.web.ts";
import {
  hasPortBinding,
  describePermissions,
  describeInstalls,
  describeRemovedInstall,
  packageCountLabel,
  packageRemovalConfirmLabel,
  packageRemovalReach,
  packageRemovalSummary,
  packageScopes,
  packageSummary,
  catalogInstallationState,
  hasAssignedConnection,
  instanceSummary,
  hasContainer,
  instanceLifecycleAction,
  pendingUpgradeVersion,
  uninstallConsequence,
} from "@/modules/applications/services/applicationPresentation.web.ts";

const applicationPresentation = {
  applicationDirectory,
  hasPortBinding,
  describePermissions,
  describeInstalls,
  describeRemovedInstall,
  packageCountLabel,
  packageRemovalConfirmLabel,
  packageRemovalReach,
  packageRemovalSummary,
  packageScopes,
  packageSummary,
  catalogInstallationState,
  hasAssignedConnection,
  instanceSummary,
  hasContainer,
  instanceLifecycleAction,
  pendingUpgradeVersion,
  uninstallConsequence,
};

export function useApplicationPresentation() {
  return applicationPresentation;
}
