import { useEffect } from "react";
import { useStore } from "zustand";
import { variableReviewStore } from "@/modules/projects/state/variableReviewStore.ts";

/** One review notice shared by the collapsed and expanded sidebar. */
export function useVariableReview(email: string) {
  const {
    email: owner,
    projects,
    load,
    dismiss,
  } = useStore(variableReviewStore);

  useEffect(() => {
    void load(email);
  }, [email, load]);

  return { projects: email && email === owner ? projects : [], dismiss };
}
