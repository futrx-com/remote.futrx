import { createContext, useContext } from "react";

// A mounted tab can be behind a detail screen or visible only during a drag.
export const ActiveScreen = createContext(true);
export const useActiveScreen = () => useContext(ActiveScreen);
