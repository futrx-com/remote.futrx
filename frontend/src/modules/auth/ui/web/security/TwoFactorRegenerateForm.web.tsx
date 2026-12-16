import { Loader } from "@/core/ui/web/icons.web.tsx";

export function TwoFactorRegenerateForm({
  code,
  setCode,
  onConfirm,
  onCancel,
  busy,
}: {
  code: string;
  setCode: (code: string) => void;
  onConfirm: () => void;
  onCancel: () => void;
  busy: boolean;
}) {
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        onConfirm();
      }}
      class="space-y-2"
    >
      <label class="block space-y-1.5">
        <span class="text-xs text-ink-300">
          Confirm with a current code or a recovery code to regenerate
        </span>
        <input
          type="text"
          value={code}
          onInput={(event) =>
            setCode((event.currentTarget as HTMLInputElement).value)
          }
          class="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
        />
      </label>
      <div class="flex items-center gap-2">
        <button
          type="submit"
          disabled={busy || !code}
          class="h-9 px-2.5 rounded bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[12.5px] font-medium disabled:opacity-50 inline-flex items-center gap-2"
        >
          {busy && <Loader class="w-3.5 h-3.5 animate-spin" />}
          Regenerate codes
        </button>
        <button
          type="button"
          onClick={onCancel}
          class="h-9 px-2.5 rounded text-ink-300 hover:text-ink-100 hover:bg-tint-strong text-[12.5px]"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}
