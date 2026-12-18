import { Key, Loader } from "@/core/ui/web/icons.web.tsx";

export function AdminSetupWaiting({ adminEmail }: { adminEmail?: string }) {
  return (
    <div className="app-shell grid place-items-center bg-app text-ink-100 p-5">
      <div className="w-full max-w-md space-y-5 text-center">
        <div className="mx-auto w-14 h-14 rounded-lg bg-accent-blue/[0.14] border border-accent-blue/25 grid place-items-center">
          <Key className="w-6 h-6 text-accent-blue" />
        </div>
        <div>
          <div className="text-lg font-semibold">
            Administrator setup required
          </div>
          <div className="text-xs text-ink-300 mt-1.5 leading-relaxed">
            The administrator{adminEmail ? ` (${adminEmail})` : ""} must create
            a local password before the workspace opens.
          </div>
        </div>
        <div className="flex items-center justify-center gap-2 text-sm text-ink-300">
          <Loader className="w-4 h-4 animate-spin" /> Waiting for the
          administrator…
        </div>
      </div>
    </div>
  );
}
