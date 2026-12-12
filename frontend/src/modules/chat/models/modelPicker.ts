import type { ChatProvider } from "@/modules/chat/models/chat.ts";

/** One selectable row: a model together with the agent that runs it. */
export interface ModelPickerEntry {
  /** Stable identity, also what a favourite is remembered by. */
  key: string;
  provider: ChatProvider;
  providerLabel: string;
  value: string;
  label: string;
  /** A model the chat uses that the provider no longer lists. */
  custom: boolean;
  /** Its agent cannot be selected right now. */
  disabled: boolean;
}

/** What the list is showing: the starred models, or one agent's. */
export type ModelPickerView =
  { kind: "favorites" } | { kind: "provider"; provider: ChatProvider };
