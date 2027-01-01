import { useState } from "react";

import { saveDraft, savedDraft } from "#core/state/draft.ts";

// Like useState, for a form. Call clear() once it is saved.
export function useDraft<T>(name: string, start: T): { value: T; set: (value: T) => void; clear: () => void } {
  const [value, setValue] = useState<T>(() => savedDraft<T>(name) ?? start);
  return {
    value,
    set: (next) => {
      setValue(next);
      saveDraft(name, next);
    },
    clear: () => {
      setValue(start);
      saveDraft(name, null);
    }
  };
}
