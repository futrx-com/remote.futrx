import { useContext } from "react";
import { TextClassContext } from "@/core/state/memory/textClassContext.mobile";

export const TextClassProvider = TextClassContext.Provider;

export function useInheritedTextClass() {
  return useContext(TextClassContext);
}
