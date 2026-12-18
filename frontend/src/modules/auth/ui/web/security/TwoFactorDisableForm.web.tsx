export function TwoFactorDisableForm({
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
      className="space-y-2"
    >
      <label className="block space-y-1.5">
        <span className="text-xs text-ink-300">
          Confirm with a current code or a recovery code to disable 2FA
        </span>
        <input
          type="text"
          value={code}
          onInput={(event) =>
            setCode((event.currentTarget as HTMLInputElement).value)
          }
          className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
        />
      </label>
      <div className="flex items-center gap-2">
        <button
          type="submit"
          disabled={busy || !code}
          className="h-9 px-2.5 rounded bg-accent-red/80 hover:bg-accent-red text-ink-900 text-[12.5px] font-medium disabled:opacity-50"
        >
          Disable
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="h-9 px-2.5 rounded text-ink-300 hover:text-ink-100 hover:bg-tint-strong text-[12.5px]"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}
