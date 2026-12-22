import { View } from "react-native";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import { useState } from "react";
import type {
  RbacDefinition,
  RbacRole,
  RbacRoleInput,
  RbacRoleRule,
} from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { BranchConfigurator } from "@/modules/permissions/ui/mobile/BranchConfigurator.tsx";
import { BranchOverviewCard } from "@/modules/permissions/ui/mobile/BranchOverviewCard.tsx";
import {
  INERT_PERMISSION_HINT,
  INERT_PERMISSION_LABEL,
} from "@/modules/permissions/constants/permissions.ts";
import { PermissionBadge } from "@/modules/permissions/ui/mobile/PermissionsPrimitives.tsx";
import { RemoveButton } from "@/core/ui/mobile/RemoveButton.tsx";
import { Modal } from "@/core/ui/mobile/Modal.tsx";

const FIELD_CLASS =
  "w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 text-sm text-ink-100";
const LABEL_CLASS = "text-xs uppercase tracking-[0.08em] text-ink-300";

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
          <Button
            onClick={onClose}
            disabled={busy}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200"
          >
            Cancel
          </Button>
          <Button
            onClick={() => void submit()}
            disabled={busy}
            className="inline-flex items-center gap-[7px] rounded-lg border border-accent-blue/40 bg-accent-blue px-[15px] py-2 text-[13px] font-semibold text-on-accent"
          >
            {busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
            <Span>{busy ? "Saving…" : "Save"}</Span>
          </Button>
        </>
      }
    >
      <Div className="gap-[7px]">
        <Span className={LABEL_CLASS}>Name</Span>
        <Input
          value={name}
          onChangeText={setName}
          autoComplete="off"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          editable={!busy}
          className={FIELD_CLASS}
        />
      </Div>
      <Div className="gap-[7px]">
        <Span className={LABEL_CLASS}>Description</Span>
        <Input
          value={description}
          onChangeText={setDescription}
          multiline
          numberOfLines={2}
          textAlignVertical="top"
          editable={!busy}
          className={FIELD_CLASS}
        />
      </Div>
      <Div className="gap-[7px]">
        <Div className="flex items-center justify-between">
          <Span className={LABEL_CLASS}>Permissions</Span>
          <Span className="text-[11.5px] text-ink-300">
            {rules.length} {plural(rules.length, "rule")} selected
          </Span>
        </Div>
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
          <Span className="text-[12.5px] text-ink-300">
            No permissions are available to grant.
          </Span>
        ) : (
          <Div className="gap-2.5">
            {branches.map((branch) => (
              <BranchOverviewCard
                key={branch.id}
                branch={branch}
                onOpen={() => setOpenBranchId(branch.id)}
              />
            ))}
          </Div>
        )}
      </Div>

      {inertRules.length > 0 && (
        <View className="gap-1.5">
          <Span accessibilityRole="header" className={LABEL_CLASS}>
            {INERT_PERMISSION_LABEL}
          </Span>
          <Span className="text-[11.5px] text-ink-300">
            {INERT_PERMISSION_HINT}
          </Span>
          <Div className="gap-1.5">
            {inertRules.map((rule) => (
              <Div
                key={rule.permission}
                className="flex items-center gap-2 rounded-md border border-line bg-tint px-3 py-2"
              >
                <Span className="min-w-0 flex-shrink truncate font-mono text-[12px] text-ink-300">
                  {rule.permission}
                </Span>
                <PermissionBadge tone={rule.effect}>
                  {rule.effect}
                </PermissionBadge>
                <PermissionBadge tone="neutral">
                  {INERT_PERMISSION_LABEL}
                </PermissionBadge>
                <Div className="ml-auto">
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
                </Div>
              </Div>
            ))}
          </Div>
        </View>
      )}

      {!!err && <Span className="text-xs text-accent-red">{err}</Span>}
    </Modal>
  );
}
