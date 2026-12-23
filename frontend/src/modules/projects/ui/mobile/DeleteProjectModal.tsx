import { useDeleteProjectConfirmation } from "@/modules/projects/hooks/useDeleteProjectConfirmation.ts";
import { Button, Div, Input, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { Modal } from "@/core/ui/mobile/Modal.tsx";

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
  const confirmationState = useDeleteProjectConfirmation<{ focus(): void }>({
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
          <Button
            onClick={confirmationState.close}
            disabled={confirmationState.deleting}
            className="rounded-lg border border-line-strong px-3.5 py-2 text-[13px] text-ink-200"
          >
            Cancel
          </Button>
          <Button
            onClick={() => void confirmationState.submit()}
            disabled={
              !confirmationState.isConfirmed || confirmationState.deleting
            }
            className={`inline-flex items-center gap-[7px] rounded-lg border px-[15px] py-2 text-[13px] font-semibold ${
              confirmationState.isConfirmed && !confirmationState.deleting
                ? "border-accent-red/40 bg-accent-red text-ink-900"
                : "border-line bg-tint-strong text-ink-400"
            }`}
          >
            {confirmationState.deleting && (
              <Ico name="Loader" className="h-3.5 w-3.5" />
            )}
            <Span>
              {confirmationState.deleting ? "Deleting…" : "Delete project"}
            </Span>
          </Button>
        </>
      }
    >
      <Div className="rounded-[10px] border border-accent-red/25 bg-accent-red/[0.07] px-3.5 py-3">
        <Span className="text-[13px] leading-5 text-ink-200">
          The <Span className="font-mono text-ink-50">{projectName}</Span>{" "}
          container, project settings, and associated chats will be permanently
          removed.
        </Span>
      </Div>

      <Div className="gap-[7px]">
        <Span className="text-xs text-ink-300">
          Type <Span className="font-mono text-ink-100">{projectName}</Span> to
          confirm
        </Span>
        <Input
          ref={confirmationState.inputRef as never}
          value={confirmationState.confirmation}
          onChangeText={confirmationState.updateConfirmation}
          onSubmitEditing={() => void confirmationState.submit()}
          autoComplete="off"
          autoCapitalize="none"
          autoCorrect={false}
          spellCheck={false}
          editable={!confirmationState.deleting}
          className="w-full rounded-[9px] border border-line-strong bg-raised px-3 py-2.5 font-mono text-sm text-ink-100"
        />
      </Div>

      {!!confirmationState.deleteError && (
        <Div className="flex items-start gap-2.5 rounded-lg border border-accent-red/30 bg-accent-red/[0.08] px-3 py-2.5">
          <Ico
            name="AlertCircle"
            className="mt-0.5 h-4 w-4 flex-none text-accent-red"
          />
          <Span className="flex-1 text-[13px] text-accent-red">
            {confirmationState.deleteError}
          </Span>
        </Div>
      )}
    </Modal>
  );
}
