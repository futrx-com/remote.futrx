import { useDeleteProjectConfirmation } from "@/modules/projects/hooks/useDeleteProjectConfirmation.ts";
import { AlertCircle, Loader } from "@/core/ui/web/icons.web.tsx";
import { Modal } from "@/core/ui/web/Modal.web.tsx";

export function DeleteProjectModal({
  open,
  projectName,
  onClose,
  onDelete,
}: {
  open: boolean;
  projectName: string;
  onClose: () => void;
  onDelete: () => Promise<void>;
}) {
  const confirmationState = useDeleteProjectConfirmation<HTMLInputElement>({
    open,
    projectName,
    onClose,
    onDelete,
  });

  return (
    <Modal
      open={open}
      titleId="delete-project-title"
      title="Delete project"
      subtitle="This action cannot be undone."
      busy={confirmationState.deleting}
      onClose={confirmationState.close}
      footer={
        <>
          <button
            type="button"
            onClick={confirmationState.close}
            disabled={confirmationState.deleting}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200 transition-colors hover:bg-tint hover:text-ink-100 disabled:opacity-45"
          >
            Cancel
          </button>
          <button
            type="button"
            onClick={() => void confirmationState.submit()}
            disabled={
              !confirmationState.isConfirmed || confirmationState.deleting
            }
            className="inline-flex items-center gap-[7px] rounded-lg border border-accent-red/40 bg-accent-red px-[15px] py-2 text-[13px] font-semibold text-ink-900 transition-colors hover:bg-accent-red/90 disabled:cursor-not-allowed disabled:border-line disabled:bg-tint-strong disabled:text-ink-400"
          >
            {confirmationState.deleting && (
              <Loader className="h-3.5 w-3.5 animate-spin" />
            )}
            {confirmationState.deleting ? "Deleting…" : "Delete project"}
          </button>
        </>
      }
    >
      <div className="rounded-[10px] border border-accent-red/25 bg-accent-red/[0.07] px-3.5 py-3 text-[13px] leading-5 text-ink-200">
        The <span className="font-mono text-ink-50">{projectName}</span>{" "}
        container, project settings, and associated chats will be permanently
        removed.
      </div>

      <div className="flex flex-col gap-[7px]">
        <label
          htmlFor="delete-project-confirmation"
          className="text-xs text-ink-300"
        >
          Type <span className="font-mono text-ink-100">{projectName}</span> to
          confirm
        </label>
        <input
          id="delete-project-confirmation"
          ref={confirmationState.inputRef}
          value={confirmationState.confirmation}
          onInput={(event) => {
            confirmationState.updateConfirmation(
              (event.target as HTMLInputElement).value,
            );
          }}
          onKeyDown={(event) => {
            if (event.key === "Enter") void confirmationState.submit();
          }}
          autoComplete="off"
          spellCheck={false}
          disabled={confirmationState.deleting}
          className="theme-submenu-surface w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 font-mono text-sm text-ink-100 outline-none transition-[border-color,box-shadow] duration-150 focus:border-accent-red/60 focus:shadow-[0_0_0_3px_rgba(255,123,114,.12)]"
        />
      </div>

      {confirmationState.deleteError && (
        <div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5 text-[13px]">
          <AlertCircle className="mt-0.5 h-4 w-4 flex-none text-accent-red" />
          <div className="break-words text-accent-red">
            {confirmationState.deleteError}
          </div>
        </div>
      )}
    </Modal>
  );
}
