import { useCallback, useEffect, useState } from "preact/hooks";
import { userService } from "@/modules/users/services/userService.ts";
import type {
  DirectoryUser,
  InviteInput,
  InviteResult,
  PasswordInviteResult,
  UserRole,
} from "@/modules/users/models/user.ts";
import { userDirectoryState } from "@/modules/users/services/userDirectoryState.ts";

export interface UserDirectory {
  users: DirectoryUser[] | null;
  loading: boolean;
  error: string | null;
  /** Invites an account. Credentials of a password invite are returned, never stored here. */
  add: (input: InviteInput) => Promise<InviteResult>;
  resetTemporaryPassword: (
    email: string,
    sendEmail: boolean,
  ) => Promise<PasswordInviteResult>;
  remove: (email: string) => Promise<void>;
  setRole: (email: string, role: UserRole) => Promise<void>;
}

export function useUserDirectory(enabled: boolean): UserDirectory {
  const [users, setUsers] = useState<DirectoryUser[] | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const load = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      setUsers(await userService.list());
    } catch (cause) {
      setError((cause as Error).message);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    if (enabled) void load();
  }, [enabled, load]);

  async function add(input: InviteInput): Promise<InviteResult> {
    const result = await userService.add(input);
    setUsers((current) => userDirectoryState.withInvited(current, result));
    return result;
  }

  async function resetTemporaryPassword(
    email: string,
    sendEmail: boolean,
  ): Promise<PasswordInviteResult> {
    const result = await userService.resetTemporaryPassword(email, sendEmail);
    setUsers((current) =>
      userDirectoryState.withTemporaryPassword(current, email),
    );
    return result;
  }

  async function remove(email: string): Promise<void> {
    await userService.remove(email);
    setUsers((current) => userDirectoryState.without(current, email));
  }

  async function setRole(email: string, role: UserRole): Promise<void> {
    await userService.setRole(email, role);
    setUsers((current) => userDirectoryState.withRole(current, email, role));
  }

  return {
    users,
    loading,
    error,
    add,
    resetTemporaryPassword,
    remove,
    setRole,
  };
}
