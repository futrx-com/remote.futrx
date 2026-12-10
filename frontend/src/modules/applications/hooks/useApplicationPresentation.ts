import {
  hasPortBinding,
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
} from "@/modules/applications/services/applicationPresentation.ts";

const applicationPresentation = {
  hasPortBinding,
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
