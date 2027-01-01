import { applicationDirectory } from "@/modules/applications/services/applicationDirectory.ts";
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
  hasFutrxApp,
  instanceProblem,
  instanceSummary,
  hasContainer,
  instanceLifecycleAction,
  pendingUpgradeVersion,
  uninstallConsequence,
} from "@/modules/applications/services/applicationPresentation.ts";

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
  hasFutrxApp,
  instanceProblem,
  instanceSummary,
  hasContainer,
  instanceLifecycleAction,
  pendingUpgradeVersion,
  uninstallConsequence,
};

export function useApplicationPresentation() {
  return applicationPresentation;
}
