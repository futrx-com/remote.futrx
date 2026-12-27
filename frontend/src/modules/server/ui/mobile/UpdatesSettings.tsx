import { View } from "react-native";
import type { ReactNode } from "react";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import type { SelfUpdateStatus } from "@/modules/server/models/selfUpdate.ts";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";
import { UpdateRunCard } from "@/modules/server/ui/mobile/UpdateRunCard.tsx";

import { ReleaseNotes } from "@/core/layouts/server/ReleaseNotes.mobile.tsx";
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
  children?: ReactNode;
}) {
  const { formatUpdateTime } = useTimeFormat();

  if (loading && status == null) {
    return (
      <Div className="flex items-center justify-center gap-2 rounded-card border border-line bg-surface px-4 py-12">
        <Ico name="Loader" className="h-4 w-4 text-ink-300" />
        <Span className="text-[13px] text-ink-300">Loading update status…</Span>
      </Div>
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
    <Div className="space-y-4">
      <Div className="overflow-hidden rounded-card border border-line bg-surface">
        <Div className="flex items-start gap-3 px-4 py-3">
          <Div className="mt-0.5 h-8 w-8 flex-none items-center justify-center rounded-control bg-tint">
            <Ico name="Download" className="h-4 w-4 text-ink-200" />
          </Div>
          <View className="min-w-0 flex-1">
            <Span
              accessibilityRole="header"
              className="text-[14.5px] font-semibold text-ink-50"
            >
              Application version
            </Span>
            <Span className="mt-0.5 text-[12.5px] leading-snug text-ink-300">
              Running{" "}
              <Span className="font-mono text-ink-100">
                {status?.currentVersion || "unknown"}
              </Span>
              {lastCheck && !lastCheck.error && (
                <>
                  {" · "}
                  {lastCheck.updateAvailable && latestTag !== ""
                    ? `release ${latestTag} is available`
                    : "up to date with the newest release"}
                  {` · checked ${formatUpdateTime(lastCheck.checkedAt)}`}
                </>
              )}
            </Span>
          </View>
          <Button
            onClick={() => void onCheck()}
            disabled={checking || runActive}
            label={checking ? "Checking…" : "Check for updates"}
            className="h-9 items-center justify-center rounded-md px-2.5 text-[12px] text-ink-200"
          >
            <Ico name="RotateCcw" className="h-3.5 w-3.5" />
          </Button>
        </Div>
        {!!lastCheck?.error && (
          <Div className="border-t border-accent-red/20 bg-accent-red/[0.05] px-4 py-2">
            <Span className="text-[12px] text-accent-red">
              The release check failed: {lastCheck.error}
            </Span>
          </Div>
        )}
        {!!error && (
          <Div className="border-t border-accent-red/20 bg-accent-red/[0.05] px-4 py-2">
            <Span className="text-[12px] text-accent-red">{error}</Span>
          </Div>
        )}
      </Div>

      {children}

      {latestTag && !lastCheck?.error && (
        <ReleaseNotes tag={latestTag} controller={releaseNotes} />
      )}

      {updateAvailable && (
        <View className="rounded-lg border border-accent-blue/25 bg-accent-blue/[0.06] p-4">
          <Span className="text-[13.5px] font-semibold text-ink-50">
            {infrastructureUpdate ? "Infrastructure" : "Application"} release{" "}
            {latestTag} is ready
          </Span>
          <Span className="mt-1 text-[12.5px] leading-relaxed text-ink-300">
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
          </Span>
          <Span className="mt-2 text-[12.5px] leading-relaxed text-accent-yellow">
            Updating stops any running agent.
          </Span>
          <Button
            onClick={() => void onApply(latestTag)}
            disabled={applying}
            className={`${BTN_PRIMARY} mt-3 self-start`}
          >
            {applying
              ? infrastructureUpdate
                ? "Starting infrastructure update…"
                : "Starting application deploy…"
              : infrastructureUpdate
                ? `Update infrastructure to ${latestTag}`
                : `Deploy ${latestTag}`}
          </Button>
        </View>
      )}

      {run && (
        <UpdateRunCard
          run={run}
          restarting={restarting}
          applying={applying}
          onRetry={onApply}
        />
      )}
    </Div>
  );
}
