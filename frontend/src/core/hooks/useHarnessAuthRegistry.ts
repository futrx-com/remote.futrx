import { harnessAuthRegistryService } from "@/core/services/harnessAuthRegistryService.ts";

const harnessAuthRegistry = { harnessAuthRegistryService };

export function useHarnessAuthRegistry() {
  return harnessAuthRegistry;
}
