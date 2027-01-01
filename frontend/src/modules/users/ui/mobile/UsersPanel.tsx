import { useDisplayName } from "@/modules/users/hooks/useDisplayName.ts";
import { View } from "react-native";
import { useState } from "react";
import { useRoleChoice } from "@/modules/users/hooks/useRoleChoice.ts";
import type { RoleChoice } from "@/modules/users/hooks/useRoleChoice.ts";
import type {
  RbacBinding,
  RbacRole,
} from "@/modules/permissions/models/rbac.ts";
import type { User, UserRole } from "@/modules/users/models/user.ts";
import { DEFAULT_USER_ROLE } from "@/modules/users/constants/user-roles.ts";
import { useConfirm } from "@/core/hooks/useConfirm.ts";
import { BTN, BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { AccountSelection } from "@/modules/users/ui/mobile/AccountSelection.tsx";
import { useHarnessAssignments } from "@/modules/users/hooks/useHarnessAssignments.ts";
import { RoleSelect } from "@/modules/users/ui/mobile/RoleSelect.tsx";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";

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

// UsersPanel is the admin-only directory for sign-in eligibility. Renders a
// friendly notice (instead of hard-failing) when the caller isn't an admin.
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
      <Div className="rounded-card border border-line bg-surface p-4 text-[13px] text-ink-300">
        Users are admin-only. Ask your admin to add or remove people.
      </Div>
    );
  }

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="flex items-start gap-3 border-b border-line px-4 py-3">
        <View className="min-w-0 flex-1">
          <Span
            accessibilityRole="header"
            className="text-[14.5px] font-semibold text-ink-50"
          >
            Users
          </Span>
          <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
            Anyone listed here can sign in. Admins manage users and delete
            projects; members can be added to specific projects.
          </Span>
        </View>
        {loading && <Ico name="Loader" className="mt-2 h-4 w-4 text-ink-300" />}
      </Div>

      <Div className="space-y-3 p-3">
        {!!error && (
          <Div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5">
            <Ico
              name="AlertCircle"
              className="mt-0.5 h-4 w-4 flex-none text-accent-red"
            />
            <Span className="flex-1 text-[13px] text-accent-red">{error}</Span>
          </Div>
        )}
        {canAddUsers ? (
          <AddUserForm
            customRoles={customRoles}
            onAdd={onAdd}
            onBindRole={onBindRole}
          />
        ) : (
          <Div className="rounded-md border border-accent-yellow/25 bg-accent-yellow/[0.08] px-3 py-2.5 text-[12.5px] text-accent-yellow">
            Configure Google sign-in above before adding users.
          </Div>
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
      </Div>
    </Div>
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

  const submit = async () => {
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
    <Div className="space-y-2 rounded-md border border-line bg-tint p-2.5">
      <Div className="gap-2">
        <Input
          keyboardType="email-address"
          value={email}
          onChangeText={setEmail}
          placeholder="someone@example.com"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          autoComplete="off"
          onSubmitEditing={() => void submit()}
          className="h-9 rounded border border-line bg-inset px-2.5 text-[13px] text-ink-50"
        />
        <RoleSelect
          value={choice}
          customRoles={customRoles}
          onSelect={setChoice}
          ariaLabel="Role for new user"
          className="h-9 rounded border border-line bg-inset px-2 text-[13px] text-ink-50"
        />
        <Button
          disabled={submitting}
          onClick={() => void submit()}
          className={`${BTN_PRIMARY} h-8 px-2.5 text-[12.5px]`}
        >
          {submitting ? "Adding…" : "Add"}
        </Button>
      </Div>
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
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
      <Div className="rounded-md border border-line bg-tint px-3 py-4 text-center text-[12.5px] text-ink-300">
        Loading users…
      </Div>
    );
  }
  if (users.length === 0) {
    return (
      <Div className="rounded-md border border-line bg-tint px-3 py-2.5 text-[13px] text-ink-300">
        No users yet.
      </Div>
    );
  }
  return (
    <Div className="space-y-2">
      {users.map((u) => (
        <Div
          key={u.email}
          className="space-y-1 rounded-md border border-line bg-tint px-3 py-2"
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
        </Div>
      ))}
    </Div>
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
    <Div className="space-y-1">
      <Div className="flex min-w-0 flex-wrap items-center gap-2">
        {!!displayName && (
          <Span className="truncate text-[12.5px] font-medium text-ink-50">
            {displayName}
          </Span>
        )}
        <Span
          className={`truncate text-[12.5px] ${displayName ? "text-ink-300" : "text-ink-50"}`}
        >
          {user.email}
        </Span>
        {user.role === "admin" && (
          <Span className="h-5 items-center rounded bg-accent-blue/[0.14] px-1.5 text-[11px] font-medium text-accent-blue">
            admin
          </Span>
        )}
        {isMember && (
          <Span className="h-5 items-center rounded bg-tint-strong px-1.5 text-[11px] font-medium text-ink-100">
            member
          </Span>
        )}
        {boundRoles.map((role) => (
          <Div
            key={role.id}
            className="inline-flex h-5 items-center rounded bg-accent-blue/[0.14] pl-1.5 pr-0.5 text-[11px] font-medium text-accent-blue"
          >
            <Span>{role.name}</Span>
            <Button
              onClick={() => void run(() => onUnbindRole(role.id))}
              disabled={busy}
              label={`Unbind ${role.name} from ${user.email}`}
              className="ml-0.5 h-4 w-4 items-center justify-center rounded"
            >
              <Ico name="X" className="h-3 w-3" />
            </Button>
          </Div>
        ))}
        {isSelf && (
          <Div className="inline-flex h-5 items-center rounded bg-accent-green/[0.10] px-1.5 text-[11px] text-accent-green">
            <Ico name="Check" className="mr-1 h-3 w-3" />
            <Span>you</Span>
          </Div>
        )}
        <Div className="ml-auto flex items-center gap-1">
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
            className="h-7 rounded border border-line bg-inset px-1.5 text-[11.5px] text-ink-50"
          />
          <RemoveButton
            onClick={() => void run(onRemove)}
            disabled={busy}
            label={`Remove ${user.email}`}
            title="Remove user"
          />
        </Div>
      </Div>
      {!!err && <Span className="text-[11.5px] text-accent-red">{err}</Span>}
    </Div>
  );
}
