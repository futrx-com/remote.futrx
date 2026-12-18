import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useState } from "react";
import type {
  RbacDefinition,
  RbacRole,
  RbacRoleInput,
  RbacRoleRule,
} from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { Loader } from "@/core/ui/web/icons.web.tsx";
import { BranchConfigurator } from "@/modules/permissions/ui/web/BranchConfigurator.web.tsx";
import { BranchOverviewCard } from "@/modules/permissions/ui/web/BranchOverviewCard.web.tsx";
import {
  INERT_PERMISSION_HINT,
  INERT_PERMISSION_LABEL,
} from "@/modules/permissions/constants/permissions.ts";
import { PermissionBadge } from "@/modules/permissions/ui/web/PermissionsPrimitives.web.tsx";
import { RemoveButton } from "@/core/ui/web/RemoveButton.web.tsx";
import { Modal } from "@/core/ui/web/Modal.web.tsx";

const FIELD_CLASS =
  "theme-submenu-surface w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 text-sm text-ink-100 outline-none transition-[border-color,box-shadow] duration-150";

// `role` present means edit; absent means create.
export function RoleFormModal({
  role,
  roles,
  definitions,
  grantAll,
  onSubmit,
  onClose,
}: {
  role?: RbacRole;
  roles: RbacRole[];
  definitions: RbacDefinition[];
  grantAll: boolean;
  onSubmit: (input: RbacRoleInput) => Promise<void>;
  onClose: () => void;
}) {
  const { plural } = useTextFormat();

  const { forms: permissionForms, branches: permissionBranches } =
    usePermissionEditor();
  const [name, setName] = useState(role?.name ?? "");
  const [description, setDescription] = useState(role?.description ?? "");
  const [rules, setRules] = useState<RbacRoleRule[]>(role?.rules ?? []);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);
  const [openBranchId, setOpenBranchId] = useState<string | null>(null);

  const branches = permissionBranches.buildBranches(
    definitions,
    rules,
    role?.rules ?? [],
    grantAll,
  );
  const inertRules = permissionBranches.inertRules(definitions, rules);
  const openBranch = branches.find((branch) => branch.id === openBranchId);

  const submit = async () => {
    const result = permissionForms.validateRole(
      { name, description, rules },
      roles,
      definitions,
      role?.id,
      grantAll,
    );
    if (!result.ok) {
      setErr(result.message);
      return;
    }
    setErr(null);
    setBusy(true);
    try {
      await onSubmit(result.input);
      onClose();
    } catch (cause) {
      setErr((cause as Error).message);
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      titleId="role-form-title"
      title={role ? "Edit role" : "Create role"}
      subtitle="A role bundles allow and deny rules that can be bound to users."
      busy={busy}
      width="lg"
      onClose={onClose}
      footer={
        <>
          <button
            type="button"
            onClick={onClose}
            disabled={busy}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200 transition-colors hover:bg-tint hover:text-ink-100 disabled:opacity-45"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={() => void submit()}
            disabled={busy}
            className="inline-flex items-center gap-[7px] rounded-lg border border-accent-blue/40 bg-accent-blue px-[15px] py-2 text-[13px] font-semibold text-on-accent transition-colors hover:bg-accent-blue/90 disabled:cursor-not-allowed disabled:border-line disabled:bg-tint-strong disabled:text-ink-400"
          >
            {busy && <Loader className="h-3.5 w-3.5 animate-spin" />}
            {busy ? "Saving…" : "Save"}
          </button>
        </>
      }
    >
      <div className="flex flex-col gap-[7px]">
        <label
          htmlFor="role-name"
          className="text-xs uppercase tracking-[0.08em] text-ink-300"
        >
          Name
        </label>
        <input
          id="role-name"
          value={name}
          onInput={(e) => setName((e.target as HTMLInputElement).value)}
          autoComplete="off"
          spellCheck={false}
          disabled={busy}
          className={FIELD_CLASS}
        />
      </div>
      <div className="flex flex-col gap-[7px]">
        <label
          htmlFor="role-description"
          className="text-xs uppercase tracking-[0.08em] text-ink-300"
        >
          Description
        </label>
        <textarea
          id="role-description"
          value={description}
          onInput={(e) =>
            setDescription((e.target as HTMLTextAreaElement).value)
          }
          rows={2}
          disabled={busy}
          className={FIELD_CLASS}
        />
      </div>
      <div className="flex flex-col gap-[7px]">
        <div className="flex items-center justify-between">
          <div className="text-xs uppercase tracking-[0.08em] text-ink-300">
            Permissions
          </div>
          <div className="text-[11.5px] text-ink-300">
            {rules.length} {plural(rules.length, "rule")} selected
          </div>
        </div>
        {openBranch ? (
          <BranchConfigurator
            key={openBranch.id}
            branch={openBranch}
            disabled={busy}
            onBack={() => setOpenBranchId(null)}
            onSetEntry={(key, state) =>
              setRules((current) =>
                permissionBranches.withState(current, key, state),
              )
            }
            onSetBranch={(state) =>
              setRules((current) =>
                permissionBranches.withBranchState(current, openBranch, state),
              )
            }
          />
        ) : branches.length === 0 ? (
          <div className="text-[12.5px] text-ink-300">
            No permissions are available to grant.
          </div>
        ) : (
          <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-2 lg:grid-cols-3">
            {branches.map((branch) => (
              <BranchOverviewCard
                key={branch.id}
                branch={branch}
                onOpen={() => setOpenBranchId(branch.id)}
              />
            ))}
          </div>
        )}
      </div>

      {inertRules.length > 0 && (
        <section
          className="flex flex-col gap-1.5"
          aria-labelledby="role-inert-rules-title"
        >
          <h4
            id="role-inert-rules-title"
            className="text-xs uppercase tracking-[0.08em] text-ink-300"
          >
            {INERT_PERMISSION_LABEL}
          </h4>
          <p className="text-[11.5px] text-ink-300">{INERT_PERMISSION_HINT}</p>
          <ul className="flex flex-col gap-1.5">
            {inertRules.map((rule) => (
              <li
                key={rule.permission}
                className="flex items-center gap-2 rounded-md border border-line bg-tint px-3 py-2"
              >
                <span
                  className="min-w-0 truncate font-mono text-[12px] text-ink-300"
                  title={rule.permission}
                >
                  {rule.permission}
                </span>
                <PermissionBadge tone={rule.effect}>
                  {rule.effect}
                </PermissionBadge>
                <PermissionBadge tone="neutral">
                  {INERT_PERMISSION_LABEL}
                </PermissionBadge>
                <div className="ml-auto">
                  <RemoveButton
                    onClick={() =>
                      setRules((current) =>
                        permissionBranches.withState(
                          current,
                          rule.permission,
                          "inherit",
                        ),
                      )
                    }
                    label={`Remove ${rule.permission}`}
                    title="Remove"
                  />
                </div>
              </li>
            ))}
          </ul>
        </section>
      )}

      {err && <div className="text-xs text-accent-red">{err}</div>}
    </Modal>
  );
}
