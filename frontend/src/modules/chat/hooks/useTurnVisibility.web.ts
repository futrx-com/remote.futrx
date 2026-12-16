import {
  hasVisibleAssistantContent,
  showTerminalTurnStatus,
  showTurnActivity,
} from "@/modules/chat/services/turnVisibility.web.ts";

const turnVisibility = {
  hasVisibleAssistantContent,
  showTerminalTurnStatus,
  showTurnActivity,
};

export function useTurnVisibility() {
  return turnVisibility;
}
