import {
  hasVisibleAssistantContent,
  showTerminalTurnStatus,
  showTurnActivity,
} from "@/modules/chat/services/web/turnVisibility.web.ts";

const turnVisibility = {
  hasVisibleAssistantContent,
  showTerminalTurnStatus,
  showTurnActivity,
};

export function useTurnVisibility() {
  return turnVisibility;
}
