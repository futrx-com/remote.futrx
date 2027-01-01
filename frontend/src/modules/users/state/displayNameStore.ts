import { createStore } from "zustand/vanilla";
import { NAMES_PER_REQUEST } from "@/modules/users/constants/user-roles.ts";
import type { DisplayNameState } from "@/modules/users/models/user.ts";
import { userApi } from "@/modules/users/transport/userApi.ts";

// Names are kept for as long as the app is open. A chat shows many messages from
// few people, so the addresses wanted in one render share a request.
export function createDisplayNameStore(
  request: (emails: string[]) => Promise<Record<string, string>>,
) {
  const asked = new Set<string>();
  let waiting: string[] = [];

  return createStore<DisplayNameState>()((set) => {
    async function load(emails: string[]) {
      try {
        const found = await request(emails);
        set((state) => ({
          names: {
            ...Object.fromEntries(
              emails.map((email) => [email, found[email] ?? ""]),
            ),
            // A name saved while this request was on its way is newer.
            ...state.names,
          },
        }));
      } catch {
        // The email is shown meanwhile; the next message from them asks again.
        for (const email of emails) asked.delete(email);
      }
    }

    function flush() {
      const emails = waiting;
      waiting = [];
      for (let i = 0; i < emails.length; i += NAMES_PER_REQUEST)
        void load(emails.slice(i, i + NAMES_PER_REQUEST));
    }

    return {
      names: {},
      want: (email) => {
        const key = displayNameKey(email);
        if (!key || asked.has(key)) return;
        asked.add(key);
        waiting.push(key);
        if (waiting.length === 1) queueMicrotask(flush);
      },
      remember: (email, name) =>
        set((state) => ({
          names: { ...state.names, [displayNameKey(email)]: name },
        })),
    };
  });
}

export function displayNameKey(email: string): string {
  return email.trim().toLowerCase();
}

export const displayNameStore = createDisplayNameStore(userApi.names);
