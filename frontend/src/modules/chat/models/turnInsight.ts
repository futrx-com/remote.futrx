export type TurnToolKind =
  "command" | "edit" | "read" | "search" | "agent" | "tool";

/** One tally in a finished turn's summary. */
export interface TurnTally {
  kind: TurnToolKind | "failed";
  count: number;
  label: string;
}

/** What a running turn is doing right now. */
export interface TurnActivityState {
  label: string;
  /** The turn cannot move until the reader answers. */
  waiting: boolean;
}

export interface TurnFileChange {
  path: string;
  action: "edited" | "written" | "added" | "deleted";
  /** Line counts summed over the turn's edits; absent when they cannot be
   *  known, such as a whole-file write over unseen content. */
  added?: number;
  removed?: number;
}
