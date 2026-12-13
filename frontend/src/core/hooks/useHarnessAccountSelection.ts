import {
  accountsForProvider,
  resolveProviderAccountId,
} from "@/core/services/harnessAccountSelectionService.ts";

const harnessAccountSelection = {
  accountsForProvider,
  resolveProviderAccountId,
};

export function useHarnessAccountSelection() {
  return harnessAccountSelection;
}
