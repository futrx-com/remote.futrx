import {
  hasPortBinding,
  describeInstalls,
  describeOutcome,
  describeRemovedInstall,
  packageCountLabel,
  packageRemovalConfirmLabel,
  packageRemovalReach,
  packageRemovalSummary,
  packageScopes,
  packageSummary,
  whereToInstall,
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
  describeOutcome,
  describeRemovedInstall,
  packageCountLabel,
  packageRemovalConfirmLabel,
  packageRemovalReach,
  packageRemovalSummary,
  packageScopes,
  packageSummary,
  whereToInstall,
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
