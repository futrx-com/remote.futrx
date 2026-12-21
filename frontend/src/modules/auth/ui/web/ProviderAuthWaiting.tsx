import { Key, Loader } from "@/core/ui/web/icons.tsx";

export function ProviderAuthWaiting({ adminEmail }: { adminEmail?: string }) {
  return (
    <div className="app-shell grid place-items-center bg-app text-ink-100 p-5">
      <div className="w-full max-w-md space-y-6 text-center">
        <div className="flex flex-col items-center gap-3">
          <div className="w-14 h-14 rounded-lg bg-accent-blue/[0.14] border border-accent-blue/25 grid place-items-center">
            <Key className="w-6 h-6 text-accent-blue" />
          </div>
          <div>
            <div className="text-lg font-semibold">
              You don't have access to an AI provider yet
            </div>
            <div className="text-xs text-ink-300 mt-1.5 leading-relaxed">
              Ask an admin
              {adminEmail ? (
                <>
                  {" "}
                  (<span className="font-mono text-ink-100">{adminEmail}</span>)
                </>
              ) : null}{" "}
              to assign you a harness account in Settings → Users. This page
              continues automatically once you have access.
            </div>
          </div>
        </div>
        <div className="flex items-center justify-center gap-2 text-ink-300 text-sm">
          <Loader className="w-4 h-4 animate-spin" /> Waiting for access…
        </div>
      </div>
    </div>
  );
}
