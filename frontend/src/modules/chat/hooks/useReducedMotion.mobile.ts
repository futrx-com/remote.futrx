import { useContext } from "react";
import { reducedMotion } from "@/modules/chat/state/reducedMotionContext";

/** Whether the person asked the system for less motion. */
export function useReducedMotion() {
  return useContext(reducedMotion);
}
