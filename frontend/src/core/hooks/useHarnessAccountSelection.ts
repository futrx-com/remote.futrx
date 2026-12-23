import {
  accountsForProvider,
  canUseAccount,
  resolveProviderAccountId,
} from "@/core/services/harnessAccountSelectionService.ts";

const harnessAccountSelection = {
  accountsForProvider,
  canUseAccount,
  resolveProviderAccountId,
};

export function useHarnessAccountSelection() {
  return harnessAccountSelection;
}
