import { useEffect } from "react";
import { useStore } from "zustand";
import { userService } from "@/modules/users/services/userService.ts";
import {
  displayNameKey,
  displayNameStore,
} from "@/modules/users/state/displayNameStore.ts";

/** What the person at this address chose to be called: "" when they chose
 *  nothing, and undefined until that is known. */
export function useDisplayName(email = ""): string | undefined {
  const name = useStore(
    displayNameStore,
    (state) => state.names[displayNameKey(email)],
  );
  useEffect(() => displayNameStore.getState().want(email), [email]);
  return name;
}

/** Saves the signed-in user's own name; an empty one shows their email again. */
export async function saveOwnDisplayName(
  email: string,
  name: string,
): Promise<void> {
  const saved = await userService.setOwnName(name);
  displayNameStore.getState().remember(email, saved.name);
}
