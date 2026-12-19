import { useContext } from "react";
import { TextClassContext } from "@/core/state/memory/textClassContext.mobile";
import { InsideTextContext } from "@/core/state/memory/insideTextContext.mobile";

export const TextClassProvider = TextClassContext.Provider;

export function useInheritedTextClass() {
  return useContext(TextClassContext);
}

export const InsideTextProvider = InsideTextContext.Provider;

export function useInsideText() {
  return useContext(InsideTextContext);
}
