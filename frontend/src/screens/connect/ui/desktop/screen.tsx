import brandMark from "../../../../../public/brand-mark.png";
import { useServerConnection } from "@/core/hooks/useServerConnection.desktop.ts";

/** Asks which Remote server to open. The only screen bundled with the app. */
export function ConnectScreen() {
  const { address, setAddress, connecting, error, submit, cancel } =
    useServerConnection();

  // On success the window goes to the server while this is still showing.
  if (connecting) {
    return (
      <div className="boot-splash" data-tauri-drag-region="">
        <img src={brandMark} alt="Connecting" />
      </div>
    );
  }

  return (
    <main
      data-tauri-drag-region="deep"
      className="grid h-screen place-items-center overflow-y-auto bg-app p-6 text-ink-100"
    >
      <form
        className="w-full max-w-sm space-y-4"
        onSubmit={(event) => {
          event.preventDefault();
          void submit();
        }}
      >
        <div className="space-y-1.5 text-center">
          <img src={brandMark} alt="" className="mx-auto mb-3 size-10" />
          <h1 className="text-2xl font-semibold tracking-tight">
            Connect to Remote
          </h1>
          <p className="text-sm leading-relaxed text-ink-300">
            Enter the address of your Remote server.
          </p>
        </div>
        <label className="block space-y-1.5">
          <span className="text-xs text-ink-300">Server address</span>
          <input
            type="text"
            inputMode="url"
            autoFocus
            autoCapitalize="off"
            autoCorrect="off"
            spellCheck={false}
            placeholder="https://remote.example.com"
            value={address}
            onChange={(event) => setAddress(event.currentTarget.value)}
            className="h-11 w-full rounded-md border border-line bg-surface px-3 text-sm text-ink-100 focus:border-accent-blue focus:outline-none disabled:opacity-60"
          />
        </label>
        <button
          type="submit"
          disabled={!address.trim()}
          className="btn btn-primary btn-lg btn-block disabled:opacity-50"
        >
          Connect
        </button>
        {cancel && (
          <button
            type="button"
            onClick={cancel}
            className="btn btn-ghost btn-lg btn-block"
          >
            Cancel
          </button>
        )}
        <div className="text-xs text-accent-red empty:hidden" role="alert">
          {error}
        </div>
      </form>
    </main>
  );
}
