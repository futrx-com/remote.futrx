// "" is a registered non-admin; their access comes from custom roles.
export type UserRole = "admin" | "";

export interface User {
  email: string;
  role: UserRole;
  addedAt: number;
  addedBy?: string;
}

export interface HarnessAssignment {
  provider: string;
  accountId: string;
  label: string;
  owner?: string;
  duplicate?: boolean;
}
export interface HarnessAssignments {
  revision: number;
  accounts: HarnessAssignment[];
}

export interface DisplayNameState {
  /** By lower-cased email: the name, or "" for someone without one. An address
   *  that is missing has not been answered yet. */
  names: Record<string, string>;
  /** Looks an address up unless that was done before. */
  want: (email: string) => void;
  /** Records a name that was just saved. */
  remember: (email: string, name: string) => void;
}
