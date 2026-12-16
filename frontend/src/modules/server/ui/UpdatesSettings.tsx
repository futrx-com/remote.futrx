import { Section } from "@/core/ui/Section.tsx";
import type { ComponentChildren } from "preact";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import type { SelfUpdateStatus } from "@/modules/server/models/selfUpdate.ts";
import { Download, Loader, RotateCcw } from "@/core/ui/icons.tsx";
import { UpdateRunCard } from "@/modules/server/ui/UpdateRunCard.tsx";

import { ReleaseNotes } from "@/modules/server/ui/ReleaseNotes.tsx";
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
  children: ComponentChildren;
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
      <div class="rounded-card border border-line bg-surface px-4 py-12 flex items-center justify-center gap-2 text-[13px] text-ink-300">
        <Loader class="w-4 h-4 animate-spin" /> Loading update status…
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
    <div class="space-y-4">
      <Section
        title="Remote version"
        Icon={Download}
        description={
          <>
            Running{" "}
            <span class="break-all font-mono text-ink-100">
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
          </>
        }
        action={
          <button
            type="button"
            aria-label="Check for updates"
            onClick={() => void onCheck()}
            disabled={checking || runActive}
            class="h-9 px-2.5 rounded-md inline-flex items-center gap-2 text-[12px] text-ink-200 hover:text-ink-50 hover:bg-tint-strong disabled:opacity-60"
          >
            <RotateCcw
              class={`w-3.5 h-3.5 ${checking ? "animate-spin" : ""}`}
            />
            <span class="hidden sm:inline">
              {checking ? "Checking…" : "Check for updates"}
            </span>
          </button>
        }
      >
        {(lastCheck?.error || error) && (
          <div
            role="alert"
            class="space-y-1 bg-accent-red/[0.05] px-4 py-2 text-[12px] text-accent-red"
          >
            {lastCheck?.error && (
              <p>The release check failed: {lastCheck.error}</p>
            )}
            {error && <p>{error}</p>}
          </div>
        )}
      </Section>

      {children}

      {latestTag && !lastCheck?.error && (
        <ReleaseNotes tag={latestTag} controller={releaseNotes} />
      )}

      {updateAvailable && (
        <section class="rounded-lg border border-accent-blue/25 bg-accent-blue/[0.06] p-4">
          <div class="text-[13.5px] font-semibold text-ink-50">
            {infrastructureUpdate ? "Infrastructure" : "Application"} release{" "}
            {latestTag} is ready
          </div>
          <p class="mt-1 text-[12.5px] leading-relaxed text-ink-300">
            {infrastructureUpdate ? (
              <>
                This release crosses a major or minor version boundary. It
                converges the host, rebuilds the application and base image, and
                recycles idle project containers. Containers with a running
                agent are skipped. Expect a few minutes where the app is
                unreachable.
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
          <button
            type="button"
            onClick={() => void onApply(latestTag)}
            disabled={applying}
            class="btn btn-primary mt-3 disabled:opacity-50"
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
