import { turnPresentationService } from "@/modules/chat/services/turnPresentationService.ts";

const turnPresentation = { turnPresentationService };

export function useTurnPresentation() {
  return turnPresentation;
}
