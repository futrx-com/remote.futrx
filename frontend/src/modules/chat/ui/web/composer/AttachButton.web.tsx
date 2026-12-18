import { type RefObject } from "react";
import { Paperclip } from "@/core/ui/web/icons.web.tsx";

export function AttachButton({
  fileInputRef,
  uploading,
  disconnected,
  unsupported,
  onFilesSelected,
}: {
  fileInputRef: RefObject<HTMLInputElement | null>;
  uploading: boolean;
  disconnected: boolean;
  unsupported?: boolean;
  onFilesSelected: (files: File[]) => void;
}) {
  return (
    <>
      <button
        type="button"
        onClick={() => fileInputRef.current?.click()}
        disabled={uploading || disconnected || unsupported}
        className="codex-icon-button ml-auto grid h-9 w-9 flex-none place-items-center rounded-control
               text-ink-400 transition-colors hover:bg-tint-strong hover:text-ink-100
               active:scale-[0.97] disabled:opacity-40 disabled:active:scale-100"
        aria-label={
          unsupported
            ? "Attachments are unavailable for this model"
            : "Attach files"
        }
        title={
          unsupported
            ? "The selected model reports text-only input"
            : "Attach (or drag-and-drop / paste images)"
        }
      >
        <Paperclip className="w-4 h-4" />
      </button>
      <input
        ref={fileInputRef}
        type="file"
        multiple
        className="hidden"
        onChange={(event) => {
          const input = event.currentTarget as HTMLInputElement;
          const files = Array.from(input.files || []);
          input.value = "";
          onFilesSelected(files);
        }}
      />
    </>
  );
}
