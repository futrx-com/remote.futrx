import { useDisplayName } from "@/modules/users/hooks/useDisplayName.ts";
import type { SyntheticEvent } from "react";
import { useHarnessAssignments } from "@/modules/users/hooks/useHarnessAssignments.ts";
import { AccountSelection } from "@/modules/users/ui/web/AccountSelection.tsx";
import { useRoleChoice } from "@/modules/users/hooks/useRoleChoice.ts";
import type { RoleChoice } from "@/modules/users/hooks/useRoleChoice.ts";
import { useState } from "react";
import type {
  RbacBinding,
  RbacRole,
} from "@/modules/permissions/models/rbac.ts";
import type { User, UserRole } from "@/modules/users/models/user.ts";
import { DEFAULT_USER_ROLE } from "@/modules/users/constants/user-roles.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { AlertCircle, Check, Loader, X } from "@/core/ui/web/icons.tsx";
import { RoleSelect } from "@/modules/users/ui/web/RoleSelect.tsx";

import { RemoveButton } from "@/core/ui/web/RemoveButton.tsx";

interface UsersPanelProps {
  currentEmail: string;
  isAdmin: boolean;
  users: User[] | null;
  loading: boolean;
  error: string | null;
  canAddUsers: boolean;
  customRoles: RbacRole[];
  bindings: RbacBinding[];
  onAdd: (email: string, role: UserRole) => Promise<void>;
  onRemove: (email: string) => Promise<void>;
  onSetRole: (email: string, role: UserRole) => Promise<void>;
  onBindRole: (email: string, roleId: string) => Promise<void>;
  onUnbindRole: (email: string, roleId: string) => Promise<void>;
}

// UsersPanel is the admin-only directory for sign-in eligibility. Mirrors
// the SecretsBody pattern: collapsible card, add-form on top, row actions
// on the right. Renders a friendly notice (instead of hard-failing) when
// the caller isn't an admin so non-admins who reach the account page still
// see something sensible.
export function UsersPanel({
  currentEmail,
  isAdmin,
  users,
  loading,
  error,
  canAddUsers,
  customRoles,
  bindings,
  onAdd,
  onRemove,
  onSetRole,
  onBindRole,
  onUnbindRole,
}: UsersPanelProps) {
  const confirm = useConfirm();

  const removeUser = async (email: string) => {
    await confirm({
      title: "Remove user",
      description: "They lose access immediately.",
      message: `${email} will no longer be able to sign in or reach any shared project.`,
      confirmLabel: "Remove user",
      pendingLabel: "Removing…",
      action: () => onRemove(email),
    });
  };

  if (!isAdmin) {
    return (
      <section className="rounded-card border border-line bg-surface p-4 text-[13px] text-ink-300">
        Users are admin-only. Ask your admin to add or remove people.
      </section>
    );
  }

  return (
    <section className="rounded-card border border-line bg-surface overflow-hidden">
      <header className="px-4 py-3 flex items-start gap-3 border-b border-line">
        <div className="flex-1 min-w-0">
          <div className="text-[14.5px] font-semibold text-ink-50">Users</div>
          <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
            Assign saved harness accounts to each user, including yourself. Each
            account can belong to one user at a time.
          </div>
        </div>
        {loading && (
          <Loader className="w-4 h-4 mt-2 text-ink-300 animate-spin" />
        )}
      </header>

      <div className="p-3 space-y-3">
        {error && (
          <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
            <AlertCircle className="w-4 h-4 mt-0.5 flex-none text-accent-red" />
            <div className="text-accent-red break-words">{error}</div>
          </div>
        )}
        {canAddUsers ? (
          <AddUserForm
            customRoles={customRoles}
            onAdd={onAdd}
            onBindRole={onBindRole}
          />
        ) : (
          <div className="rounded-md border border-accent-yellow/25 bg-accent-yellow/[0.08] px-3 py-2.5 text-[12.5px] text-accent-yellow">
            Configure Google sign-in above before adding users.
          </div>
        )}
        <UserList
          users={users ?? []}
          loading={loading && users == null}
          currentEmail={currentEmail}
          onRemove={removeUser}
          customRoles={customRoles}
          bindings={bindings}
          onSetRole={onSetRole}
          onBindRole={onBindRole}
          onUnbindRole={onUnbindRole}
        />
      </div>
    </section>
  );
}

function AddUserForm({
  customRoles,
  onAdd,
  onBindRole,
}: {
  customRoles: RbacRole[];
  onAdd: (email: string, role: UserRole) => Promise<void>;
  onBindRole: (email: string, roleId: string) => Promise<void>;
}) {
  const [email, setEmail] = useState("");
  const [choice, setChoice] = useState<RoleChoice>({
    kind: "base",
    role: DEFAULT_USER_ROLE,
  });
  const [submitting, setSubmitting] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const submit = async (e: SyntheticEvent) => {
    e.preventDefault();
    const em = email.trim().toLowerCase();
    if (!em) {
      setErr("Email is required.");
      return;
    }
    if (!/^[^@\s]+@[^@\s]+\.[^@\s]+$/.test(em)) {
      setErr("That doesn't look like an email.");
      return;
    }
    setErr(null);
    setSubmitting(true);
    try {
      await onAdd(em, choice.kind === "base" ? choice.role : DEFAULT_USER_ROLE);
      setEmail("");
      setChoice({ kind: "base", role: DEFAULT_USER_ROLE });
      if (choice.kind === "custom") await onBindRole(em, choice.roleId);
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <form
      onSubmit={submit}
      className="rounded-md border border-line bg-tint p-2.5 space-y-2"
    >
      <div className="grid gap-2 sm:grid-cols-[2fr_auto_auto] items-center">
        <input
          type="email"
          value={email}
          onInput={(e) => setEmail((e.target as HTMLInputElement).value)}
          placeholder="someone@example.com"
          spellCheck={false}
          autoComplete="off"
          className="h-9 px-2.5 rounded border border-line bg-inset text-[13px] text-ink-50 placeholder-ink-400 focus:outline-none focus:border-accent-blue/50"
        />
        <RoleSelect
          value={choice}
          customRoles={customRoles}
          onSelect={setChoice}
          ariaLabel="Role for new user"
          className="h-9 px-2 rounded border border-line bg-inset text-[13px] text-ink-50 focus:outline-none focus:border-accent-blue/50"
        />
        <button
          type="submit"
          disabled={submitting}
          className="btn btn-primary btn-sm disabled:opacity-50"
        >
          {submitting ? "Adding…" : "Add"}
        </button>
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </form>
  );
}

function UserList({
  users,
  loading,
  currentEmail,
  customRoles,
  bindings,
  onRemove,
  onSetRole,
  onBindRole,
  onUnbindRole,
}: {
  users: User[];
  loading: boolean;
  currentEmail: string;
  customRoles: RbacRole[];
  bindings: RbacBinding[];
  onRemove: (email: string) => Promise<void>;
  onSetRole: (email: string, role: UserRole) => Promise<void>;
  onBindRole: (email: string, roleId: string) => Promise<void>;
  onUnbindRole: (email: string, roleId: string) => Promise<void>;
}) {
  const { boundCustomRoles } = useRoleChoice();
  const assignments = useHarnessAssignments(users);

  if (loading) {
    return (
      <div className="rounded-md border border-line bg-tint px-3 py-4 text-center text-[12.5px] text-ink-300">
        Loading users…
      </div>
    );
  }
  if (users.length === 0) {
    return (
      <div className="rounded-md border border-line bg-tint px-3 py-2.5 text-[13px] text-ink-300">
        No users yet.
      </div>
    );
  }
  return (
    <div className="space-y-2">
      {users.map((u) => (
        <div
          key={u.email}
          className="rounded-md border border-line bg-tint px-3 py-2 space-y-1"
        >
          <UserRow
            user={u}
            isSelf={u.email === currentEmail.toLowerCase()}
            customRoles={customRoles}
            boundRoles={boundCustomRoles(bindings, customRoles, u.email)}
            onRemove={() => onRemove(u.email)}
            onSetRole={(r) => onSetRole(u.email, r)}
            onBindRole={(roleId) => onBindRole(u.email, roleId)}
            onUnbindRole={(roleId) => onUnbindRole(u.email, roleId)}
          />
          <AccountSelection email={u.email} editor={assignments} />
        </div>
      ))}
    </div>
  );
}

function UserRow({
  user,
  isSelf,
  customRoles,
  boundRoles,
  onRemove,
  onSetRole,
  onBindRole,
  onUnbindRole,
}: {
  user: User;
  isSelf: boolean;
  customRoles: RbacRole[];
  boundRoles: RbacRole[];
  onRemove: () => Promise<void>;
  onSetRole: (role: UserRole) => Promise<void>;
  onBindRole: (roleId: string) => Promise<void>;
  onUnbindRole: (roleId: string) => Promise<void>;
}) {
  const { appliesMemberRole } = useRoleChoice();

  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    setErr(null);
    try {
      await action();
    } catch (e) {
      setErr((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const displayName = useDisplayName(user.email);
  const isMember = appliesMemberRole(user, boundRoles, customRoles);

  const changeRole = (next: RoleChoice) => {
    if (next.kind === "custom") {
      // Bind before demoting so a failed bind never strips administrator.
      return run(async () => {
        await onBindRole(next.roleId);
        if (user.role === "admin") await onSetRole("");
      });
    }
    if (next.role === "") {
      // Member is the default: it applies once no other platform role does.
      if (user.role !== "admin" && boundRoles.length === 0) return;
      return run(async () => {
        if (user.role === "admin") await onSetRole("");
        for (const role of boundRoles) await onUnbindRole(role.id);
      });
    }
    if (next.role === user.role) return;
    return run(() => onSetRole(next.role));
  };

  return (
    <div className="rounded-md border border-line bg-tint px-3 py-2 space-y-1">
      <div className="flex items-center gap-2 min-w-0">
        {displayName && (
          <span className="text-[12.5px] font-medium text-ink-50 truncate">
            {displayName}
          </span>
        )}
        <span
          className={`text-[12.5px] truncate ${displayName ? "text-ink-300" : "text-ink-50"}`}
          title={user.email}
        >
          {user.email}
        </span>
        {user.role === "admin" && (
          <span className="inline-flex items-center h-5 px-1.5 rounded text-[11px] font-medium text-accent-blue bg-accent-blue/[0.14]">
            admin
          </span>
        )}
        {isMember && (
          <span
            className="inline-flex items-center h-5 px-1.5 rounded text-[11px] font-medium text-ink-100 bg-tint-strong"
            title="Default role for users without another role"
          >
            member
          </span>
        )}
        {boundRoles.map((role) => (
          <span
            key={role.id}
            className="inline-flex items-center h-5 pl-1.5 pr-0.5 rounded text-[11px] font-medium text-accent-blue bg-accent-blue/[0.14]"
            title={role.description || role.name}
          >
            {role.name}
            <button
              type="button"
              onClick={() => run(() => onUnbindRole(role.id))}
              disabled={busy}
              className="ml-0.5 h-4 w-4 grid place-items-center rounded hover:bg-tint-strong disabled:opacity-50"
              aria-label={`Unbind ${role.name} from ${user.email}`}
              title="Unbind role"
            >
              <X className="w-3 h-3" />
            </button>
          </span>
        ))}
        {isSelf && (
          <span className="inline-flex items-center h-5 px-1.5 rounded text-[11px] text-accent-green bg-accent-green/[0.10]">
            <Check className="w-3 h-3 mr-1" /> you
          </span>
        )}
        <div className="ml-auto flex items-center gap-1">
          <RoleSelect
            value={
              user.role !== "admin" && boundRoles.length > 0
                ? { kind: "custom", roleId: boundRoles[0].id }
                : { kind: "base", role: user.role }
            }
            customRoles={customRoles}
            boundRoleIds={new Set(boundRoles.map((role) => role.id))}
            disabled={busy}
            onSelect={changeRole}
            ariaLabel={`Role for ${user.email}`}
            title="Change role"
            wrapperClass="w-auto"
            className="h-7 px-1.5 rounded border border-line bg-inset text-[11.5px] text-ink-50 focus:outline-none focus:border-accent-blue/50 disabled:opacity-50"
          />
          <RemoveButton
            onClick={() => run(onRemove)}
            disabled={busy}
            label={`Remove ${user.email}`}
            title="Remove user"
          />
        </div>
      </div>
      {err && <div className="text-[11.5px] text-accent-red">{err}</div>}
    </div>
  );
}
