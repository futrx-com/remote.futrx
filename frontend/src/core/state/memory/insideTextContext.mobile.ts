import { createContext } from "react";

/** True under a Text, where nested text flows inline as `<span>` in `<span>` does. */
export const InsideTextContext = createContext(false);
