import { QrCode } from "@/core/ui/web/QrCode.web.tsx";
import { Loader } from "@/core/ui/web/icons.web.tsx";

export function TwoFactorEnrollForm({
  otpauthUrl,
  secret,
  confirmCode,
  setConfirmCode,
  onConfirm,
  onCancel,
  busy,
}: {
  otpauthUrl: string;
  secret: string;
  confirmCode: string;
  setConfirmCode: (code: string) => void;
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
      className="space-y-3"
    >
      <div className="flex flex-col sm:flex-row gap-3">
        <QrCode
          value={otpauthUrl}
          size={160}
          className="rounded bg-white p-2 flex-none"
        />
        <div className="flex-1 min-w-0 space-y-1.5">
          <div className="text-[12px] text-ink-300">
            Scan with your authenticator app, or enter this secret manually:
          </div>
          <code className="block break-all rounded bg-inset border border-line px-2.5 py-2 text-[11.5px] text-ink-100">
            {secret}
          </code>
        </div>
      </div>
      <label className="block space-y-1.5">
        <span className="text-xs text-ink-300">
          Code from your authenticator app
        </span>
        <input
          type="text"
          inputMode="numeric"
          value={confirmCode}
          onInput={(event) =>
            setConfirmCode((event.currentTarget as HTMLInputElement).value)
          }
          className="w-full h-10 rounded-md bg-inset border border-line px-3 text-sm text-ink-100 focus:outline-none focus:border-accent-blue"
        />
      </label>
      <div className="flex items-center gap-2">
        <button
          type="submit"
          disabled={busy}
          className="h-10 px-3 rounded-md bg-accent-blue/80 hover:bg-accent-blue text-on-accent text-[13px] font-medium disabled:opacity-50 inline-flex items-center gap-2"
        >
          {busy && <Loader className="w-3.5 h-3.5 animate-spin" />}
          Confirm
        </button>
        <button
          type="button"
          onClick={onCancel}
          className="h-10 px-3 rounded-md text-ink-300 hover:text-ink-100 hover:bg-tint-strong text-[13px]"
        >
          Cancel
        </button>
      </div>
    </form>
  );
}
