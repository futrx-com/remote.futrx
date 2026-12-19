import { useState } from "react";
import type { RbacRole } from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { Modal } from "@/core/ui/mobile/Modal.tsx";

export function DeleteRoleModal({
  role,
  bindingCount,
  onDelete,
  onClose,
}: {
  role: RbacRole;
  bindingCount: number;
  onDelete: (unbind: boolean) => Promise<void>;
  onClose: () => void;
}) {
  const { errors: permissionErrors } = usePermissionEditor();
  const [typed, setTyped] = useState("");
  const [unbind, setUnbind] = useState(false);
  const [showUnbind, setShowUnbind] = useState(bindingCount > 0);
  const [busy, setBusy] = useState(false);
  const [err, setErr] = useState<string | null>(null);

  const canSubmit = typed === role.name && (!showUnbind || unbind);

  const submit = async () => {
    setErr(null);
    setBusy(true);
    try {
      await onDelete(unbind);
      onClose();
    } catch (cause) {
      if (permissionErrors.isRoleStillBound(cause)) setShowUnbind(true);
      setErr(permissionErrors.deleteRoleErrorMessage(cause));
      setBusy(false);
    }
  };

  return (
    <Modal
      open
      titleId="delete-role-title"
      title="Delete role"
      subtitle="This action cannot be undone."
      busy={busy}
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
            disabled={!canSubmit || busy}
            className={`inline-flex items-center gap-[7px] rounded-lg border px-[15px] py-2 text-[13px] font-semibold ${
              canSubmit && !busy
                ? "border-accent-red/40 bg-accent-red text-ink-900"
                : "border-line bg-tint-strong text-ink-400"
            }`}
          >
            {busy && <Ico name="Loader" className="h-3.5 w-3.5" />}
            <Span>{busy ? "Removing…" : "Remove"}</Span>
          </Button>
        </>
      }
    >
      <Div className="rounded-[10px] border border-accent-red/25 bg-accent-red/[0.07] px-3.5 py-3">
        <Span className="text-[13px] leading-5 text-ink-200">
          Role <Span className="font-mono text-ink-50">{role.name}</Span> will
          be deleted.
        </Span>
      </Div>
      {showUnbind && (
        <Button
          accessibilityRole="checkbox"
          accessibilityState={{ checked: unbind }}
          onClick={() => setUnbind((current) => !current)}
          disabled={busy}
          className="flex items-start gap-2"
        >
          <Div
            className={`mt-0.5 h-4 w-4 items-center justify-center rounded border ${
              unbind
                ? "border-accent-blue bg-accent-blue"
                : "border-line-strong"
            }`}
          >
            {unbind && <Ico name="Check" className="h-3 w-3 text-on-accent" />}
          </Div>
          <Span className="flex-1 text-[13px] text-ink-200">
            Also remove its bindings
            {bindingCount > 0 ? ` (${bindingCount})` : ""}
          </Span>
        </Button>
      )}
      <Input
        value={typed}
        onChangeText={setTyped}
        placeholder={role.name}
        autoComplete="off"
        autoCapitalize="none"
        autoCorrect={false}
        spellCheck={false}
        editable={!busy}
        accessibilityLabel={`Type ${role.name} to confirm`}
        className="w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 font-mono text-sm text-ink-100"
      />
      {!!err && <Span className="text-xs text-accent-red">{err}</Span>}
    </Modal>
  );
}
