import type { ReactNode } from "react";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import type { SelfUpdateStatus } from "@/modules/server/models/selfUpdate.ts";
import { Download, Loader, RotateCcw } from "@/core/ui/web/icons.tsx";
import { UpdateRunCard } from "@/modules/server/ui/web/UpdateRunCard.tsx";

import { ReleaseNotes } from "@/core/layouts/server/ReleaseNotes.web.tsx";
import type { ReleaseNotesController } from "@/modules/server/hooks/useReleaseNotes.ts";

export function UpdatesSettings({
  children,
  status,
  updateTag,
  releaseNotes,
  loading,
  checking,
  applying,
  restarting,
  error,
  onCheck,
  onApply,
}: {
  children: ReactNode;
  status: SelfUpdateStatus | null;
  updateTag: string | null;
  releaseNotes: ReleaseNotesController;
  loading: boolean;
  checking: boolean;
  applying: boolean;
  restarting: boolean;
  error: string | null;
  onCheck: () => Promise<void>;
  onApply: (tag?: string) => Promise<void>;
}) {
  const { formatUpdateTime } = useTimeFormat();

  if (loading && status == null) {
    return (
      <div className="rounded-card border border-line bg-surface px-4 py-12 flex items-center justify-center gap-2 text-[13px] text-ink-300">
        <Loader className="w-4 h-4 animate-spin" /> Loading update status…
      </div>
    );
  }

  const run = status?.run ?? null;
  const lastCheck = status?.lastCheck ?? null;
  const runActive = run?.state === "running";
  const latestTag = lastCheck?.latestTag ?? "";
  const updateAvailable = updateTag !== null;
  const updateKind = lastCheck?.updateKind ?? "infrastructure";
  const infrastructureUpdate = updateKind === "infrastructure";

  return (
    <div className="space-y-4">
      <section className="rounded-card border border-line bg-surface overflow-hidden">
        <header className="px-4 py-3 flex items-start gap-3">
          <div className="mt-0.5 grid h-8 w-8 flex-none place-items-center rounded-control bg-tint">
            <Download className="w-4 h-4 text-ink-200" />
          </div>
          <div className="flex-1 min-w-0">
            <div className="text-[14.5px] font-semibold text-ink-50">
              Remote version
            </div>
            <div className="text-[12.5px] text-ink-300 mt-0.5 leading-snug">
              Running{" "}
              <span className="font-mono text-ink-100">
                {status?.currentVersion || "unknown"}
              </span>
              {lastCheck && !lastCheck.error && (
                <>
                  {" · "}
                  {lastCheck.updateAvailable && latestTag !== ""
                    ? `release ${latestTag} is available`
                    : "up to date with the newest release"}
                  {` · checked ${formatUpdateTime(lastCheck.checkedAt)}`}
                </>
              )}
            </div>
          </div>
          <button
            type="button"
            aria-label="Check for updates"
            onClick={() => void onCheck()}
            disabled={checking || runActive}
            className="h-9 px-2.5 rounded-md inline-flex items-center gap-2 text-[12px] text-ink-200 hover:text-ink-50 hover:bg-tint-strong disabled:opacity-60"
          >
            <RotateCcw
              className={`w-3.5 h-3.5 ${checking ? "animate-spin" : ""}`}
            />
            <span className="hidden sm:inline">
              {checking ? "Checking…" : "Check for updates"}
            </span>
          </button>
        </header>
        {lastCheck?.error && (
          <div className="border-t border-accent-red/20 bg-accent-red/[0.05] px-4 py-2 text-[12px] text-accent-red">
            The release check failed: {lastCheck.error}
          </div>
        )}
        {error && (
          <div className="border-t border-accent-red/20 bg-accent-red/[0.05] px-4 py-2 text-[12px] text-accent-red">
            {error}
          </div>
        )}
      </section>

      {children}

      {latestTag && !lastCheck?.error && (
        <ReleaseNotes tag={latestTag} controller={releaseNotes} />
      )}

      {updateAvailable && (
        <section className="rounded-lg border border-accent-blue/25 bg-accent-blue/[0.06] p-4">
          <div className="text-[13.5px] font-semibold text-ink-50">
            {infrastructureUpdate ? "Infrastructure" : "Application"} release{" "}
            {latestTag} is ready
          </div>
          <p className="mt-1 text-[12.5px] leading-relaxed text-ink-300">
            {infrastructureUpdate ? (
              <>
                This release crosses a major or minor version boundary. It
                converges the host and rebuilds the application. If the base
                image changed, it also rebuilds that image and replaces the
                project containers made from the old one. Expect a few minutes
                where the app is unreachable.
              </>
            ) : (
              <>
                This patch release rebuilds and restarts the frontend/backend
                application only. Host configuration, the base image, and
                project containers remain unchanged. Expect a brief reconnect
                while the service restarts.
              </>
            )}
          </p>
          <p className="mt-2 text-[12.5px] leading-relaxed text-accent-yellow">
            Updating stops any running agent.
          </p>
          <button
            type="button"
            onClick={() => void onApply(latestTag)}
            disabled={applying}
            className="btn btn-primary mt-3 disabled:opacity-50"
          >
            {applying
              ? infrastructureUpdate
                ? "Starting infrastructure update…"
                : "Starting application deploy…"
              : infrastructureUpdate
                ? `Update infrastructure to ${latestTag}`
                : `Deploy ${latestTag}`}
          </button>
        </section>
      )}

      {run && (
        <UpdateRunCard
          run={run}
          restarting={restarting}
          applying={applying}
          onRetry={onApply}
        />
      )}
    </div>
  );
}
