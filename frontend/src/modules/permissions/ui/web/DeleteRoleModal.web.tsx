import { useState } from "react";
import type { RbacRole } from "@/modules/permissions/models/rbac.ts";
import { usePermissionEditor } from "@/modules/permissions/hooks/usePermissionEditor.ts";
import { Loader } from "@/core/ui/web/icons.web.tsx";
import { Modal } from "@/core/ui/web/Modal.web.tsx";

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
            disabled={!canSubmit || busy}
            className="inline-flex items-center gap-[7px] rounded-lg border border-accent-red/40 bg-accent-red px-[15px] py-2 text-[13px] font-semibold text-ink-900 transition-colors hover:bg-accent-red/90 disabled:cursor-not-allowed disabled:border-line disabled:bg-tint-strong disabled:text-ink-400"
          >
            {busy && <Loader className="h-3.5 w-3.5 animate-spin" />}
            {busy ? "Removing…" : "Remove"}
          </button>
        </>
      }
    >
      <div className="rounded-[10px] border border-accent-red/25 bg-accent-red/[0.07] px-3.5 py-3 text-[13px] leading-5 text-ink-200">
        Role <span className="font-mono text-ink-50">{role.name}</span> will be
        deleted.
      </div>
      {showUnbind && (
        <label className="flex items-start gap-2 text-[13px] text-ink-200">
          <input
            type="checkbox"
            checked={unbind}
            onChange={(e) => setUnbind((e.target as HTMLInputElement).checked)}
            disabled={busy}
            className="mt-0.5"
          />
          <span>
            Also remove its bindings
            {bindingCount > 0 ? ` (${bindingCount})` : ""}
          </span>
        </label>
      )}
      <input
        value={typed}
        onInput={(e) => setTyped((e.target as HTMLInputElement).value)}
        placeholder={role.name}
        autoComplete="off"
        spellCheck={false}
        disabled={busy}
        className="theme-submenu-surface w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 font-mono text-sm text-ink-100 outline-none transition-[border-color,box-shadow] duration-150 focus:border-accent-red/60 focus:shadow-[0_0_0_3px_rgba(255,123,114,.12)]"
        aria-label={`Type ${role.name} to confirm`}
      />
      {err && <div className="text-xs text-accent-red">{err}</div>}
    </Modal>
  );
}
