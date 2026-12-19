import { ScrollView } from "react-native";
import { useTimeFormat } from "@/core/hooks/useTimeFormat.ts";
import { useTextFormat } from "@/core/hooks/useTextFormat.ts";
import type {
  SelfUpdateProgress,
  SelfUpdateRun,
} from "@/modules/server/models/selfUpdate.ts";
import { BTN_PRIMARY } from "@/core/ui/mobile/buttonClasses.ts";
import { Button, Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function UpdateRunCard({
  run,
  restarting,
  applying,
  onRetry,
}: {
  run: SelfUpdateRun;
  restarting: boolean;
  applying?: boolean;
  onRetry?: (target: string) => Promise<void> | void;
}) {
  const { formatUpdateTime, formatUpdateRelativeTime } = useTimeFormat();
  const { plural } = useTextFormat();

  const setupFailures = run.progress?.setupFailures ?? [];

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="border-b border-line px-4 py-3">
        {run.state === "running" && (
          <Div className="flex items-center gap-2">
            <Ico name="Loader" className="h-4 w-4 text-accent-blue" />
            <Span className="flex-1 text-[13.5px] font-semibold text-ink-50">
              {run.updateKind === "application"
                ? `Deploying application release ${run.target}…`
                : `Updating infrastructure to ${run.target}…`}
            </Span>
          </Div>
        )}
        {run.state === "succeeded" && (
          <Span className="text-[13.5px] font-semibold text-accent-green">
            {run.updateKind === "application" ? "Deployed" : "Updated to"}{" "}
            {run.target}
          </Span>
        )}
        {run.state === "failed" && (
          <Div className="flex items-center gap-2">
            <Ico
              name="AlertCircle"
              className="h-4 w-4 flex-none text-accent-red"
            />
            <Span className="flex-1 text-[13.5px] font-semibold text-accent-red">
              {run.updateKind === "application" ? "Deployment of" : "Update to"}{" "}
              {run.target} failed
              {typeof run.exitCode === "number"
                ? ` (exit ${run.exitCode})`
                : ""}
            </Span>
          </Div>
        )}
        <Span className="mt-0.5 text-[12px] text-ink-300">
          Started {formatUpdateTime(run.startedAt)}
          {run.startedBy ? ` by ${run.startedBy}` : ""}
          {run.finishedAt
            ? ` · finished ${formatUpdateTime(run.finishedAt)}`
            : ""}
        </Span>
        {run.state === "running" && restarting && (
          <Span className="mt-2 text-[12px] text-accent-yellow">
            {run.updateKind === "application"
              ? "The application is restarting. The update continues in the background and this page will reconnect automatically."
              : "The application is briefly restarting. The update continues in the background and this page will reconnect automatically."}
          </Span>
        )}
        {run.state === "running" && run.progress && (
          <UpdateProgress progress={run.progress} />
        )}
        {setupFailures.length > 0 && (
          <Span
            accessibilityRole="summary"
            className="mt-2 text-[12px] text-accent-yellow"
          >
            {setupFailures.length}{" "}
            {plural(
              setupFailures.length,
              "project reported a setup failure",
              "projects reported setup failures",
            )}
            : {setupFailures.join(", ")}. Automatic repair is attempted after
            the update. Check each project's settings or Automatic setup repair
            chat for its current result.
          </Span>
        )}
        {run.state === "failed" && onRetry && (
          <Button
            onClick={() => void onRetry(run.target)}
            disabled={applying}
            className={`${BTN_PRIMARY} mt-2.5 h-8 self-start px-2.5 text-[12.5px] font-medium`}
          >
            <Ico name="RotateCcw" className="h-3.5 w-3.5" />
            <Span>
              {applying
                ? run.updateKind === "application"
                  ? `Retrying deploy of ${run.target}…`
                  : `Retrying update to ${run.target}…`
                : run.updateKind === "application"
                  ? `Retry deploy of ${run.target}`
                  : `Retry update to ${run.target}`}
            </Span>
          </Button>
        )}
      </Div>
      {!!run.log && (
        <Div className="bg-inset">
          <Span className="px-4 pt-2.5 text-[10.5px] text-ink-400">
            Installer log
            {run.logUpdatedAt
              ? ` · updated ${formatUpdateRelativeTime(run.logUpdatedAt)}`
              : ""}
          </Span>
          <ScrollView className="max-h-72" nestedScrollEnabled>
            <Span className="px-4 pb-3 pt-1.5 font-mono text-[11px] leading-snug text-ink-200">
              {run.log}
            </Span>
          </ScrollView>
        </Div>
      )}
    </Div>
  );
}

function UpdateProgress({ progress }: { progress: SelfUpdateProgress }) {
  const { formatUpdateRelativeTime } = useTimeFormat();

  const completed = Math.min(progress.completed ?? 0, progress.total ?? 0);

  return (
    <Div className="mt-3 rounded-md border border-line bg-inset px-3 py-2.5">
      <Div className="flex items-center justify-between gap-3">
        <Span className="flex-1 text-[12px] font-medium text-ink-100">
          {progress.message}
        </Span>
        {progress.total != null && progress.total > 0 && (
          <Span className="flex-none font-mono text-[12px] text-ink-300">
            {completed}/{progress.total}
          </Span>
        )}
      </Div>
      {!!progress.currentItem && (
        <Span className="mt-1 text-[11.5px] text-ink-300">
          Current workspace:{" "}
          <Span className="font-mono text-ink-200">{progress.currentItem}</Span>
        </Span>
      )}
      {progress.total != null && progress.total > 0 && (
        <Div
          accessibilityRole="progressbar"
          accessibilityLabel={progress.message}
          accessibilityValue={{ min: 0, max: progress.total, now: completed }}
          className="mt-2 h-1.5 overflow-hidden rounded-full bg-tint-strong"
        >
          <Div
            className="h-full rounded-full bg-accent-blue"
            style={{
              width: `${Math.min(100, (completed / progress.total) * 100)}%`,
            }}
          />
        </Div>
      )}
      <Span className="mt-1.5 text-[10.5px] text-ink-400">
        Progress updated {formatUpdateRelativeTime(progress.updatedAt)}
      </Span>
    </Div>
  );
}
