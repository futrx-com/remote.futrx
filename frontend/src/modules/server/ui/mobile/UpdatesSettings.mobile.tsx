import { useState } from "react";
import { Text } from "react-native";
import { useTimeFormat } from "@/core/hooks/useTimeFormat";
import { SettingsPanel } from "@/core/ui/mobile/SettingsPanel";
import { Button, Div, Ico, Span } from "@/core/ui/mobile/Dom";
import { useSelfUpdate } from "@/modules/server/hooks/useSelfUpdate";
import { useReleaseNotes } from "@/modules/server/hooks/useReleaseNotes";
import { Markdown } from "@/modules/chat/ui/mobile/Transcript";

const action =
  "flex min-h-9 items-center gap-2 self-start rounded-md border border-line px-2.5 text-xs text-ink-200";

export function UpdatesSettings({ admin }: { admin: boolean }) {
  const updates = useSelfUpdate(admin);
  const last = updates.status?.lastCheck;
  const run = updates.status?.run;
  const notes = useReleaseNotes(admin && !last?.error, last?.latestTag);
  const { formatUpdateTime } = useTimeFormat();
  const [confirm, setConfirm] = useState<string>();
  const [showLog, setShowLog] = useState(false);
  if (!admin)
    return (
      <SettingsPanel
        title="Application version"
        icon="Download"
        description="Application updates are managed by server administrators."
      />
    );
  const tag = updates.updateTag;
  const active = run?.state === "running";
  const infrastructure = last?.updateKind !== "application";
  return (
    <Div className="gap-4">
      <SettingsPanel
        title="Application version"
        icon="Download"
        description={
          updates.loading
            ? "Loading update status…"
            : [
                `Running ${updates.status?.currentVersion || "unknown"}`,
                last && !last.error
                  ? tag
                    ? `release ${tag} is available`
                    : "up to date with the newest release"
                  : "",
                last && !last.error
                  ? `checked ${formatUpdateTime(last.checkedAt)}`
                  : "",
              ]
                .filter(Boolean)
                .join(" · ")
        }
        actions={
          <Button
            label="Check for updates"
            onClick={() => void updates.check()}
            disabled={updates.loading || updates.checking || active}
            className={action}
          >
            <Ico name="RotateCcw" className="h-3.5 w-3.5" />
            <Span>{updates.checking ? "Checking…" : "Check for updates"}</Span>
          </Button>
        }
      >
        {!!(last?.error || updates.error) && (
          <Div
            accessibilityRole="alert"
            className="px-4 py-2 text-xs text-accent-red"
          >
            {last?.error || updates.error}
          </Div>
        )}
      </SettingsPanel>
      {!!last?.latestTag && !last.error && (
        <SettingsPanel
          title={`Release notes · ${last.latestTag}`}
          icon="Download"
        >
          <Div className="gap-2 p-4">
            {notes.loading ? (
              <Span className="text-xs text-ink-300">
                Loading release notes…
              </Span>
            ) : notes.error ? (
              <>
                <Span className="text-xs text-accent-red">{notes.error}</Span>
                <Button className={action} onClick={notes.retry}>
                  Try again
                </Button>
              </>
            ) : notes.notes?.body ? (
              <Markdown value={notes.notes.body} />
            ) : (
              <Span className="text-xs text-ink-400">
                No release notes are available.
              </Span>
            )}
          </Div>
        </SettingsPanel>
      )}
      {!!tag && !active && (
        <Div className="gap-2 rounded-lg border border-accent-blue/25 bg-accent-blue/[0.06] p-4">
          <Span className="text-[13.5px] font-semibold text-ink-50">{`${infrastructure ? "Infrastructure" : "Application"} release ${tag} is ready`}</Span>
          <Span className="text-[12.5px] leading-relaxed text-ink-300">
            {infrastructure
              ? "This release updates the host, rebuilds the application and base image, and recycles idle project containers."
              : "This patch release rebuilds and restarts the frontend and backend. Expect a brief reconnect while the service restarts."}
          </Span>
          <Div className="flex flex-wrap gap-2">
            <Button
              disabled={updates.applying}
              onClick={() => {
                if (confirm !== tag) {
                  setConfirm(tag);
                  return;
                }
                setConfirm(undefined);
                void updates.apply(tag);
              }}
              className="min-h-9 self-start justify-center rounded-md bg-accent-blue px-3 text-[13px] text-on-accent"
            >
              {updates.applying
                ? "Starting update…"
                : confirm === tag
                  ? "Confirm installation"
                  : infrastructure
                    ? `Update infrastructure to ${tag}`
                    : `Deploy ${tag}`}
            </Button>
            {confirm === tag && (
              <Button className={action} onClick={() => setConfirm(undefined)}>
                Cancel
              </Button>
            )}
          </Div>
        </Div>
      )}
      {!!run && (
        <SettingsPanel
          title="Installer log"
          icon="Download"
          description={
            updates.restarting
              ? "Waiting for the server to reconnect…"
              : `${run.target} · ${run.state}`
          }
        >
          <Div className="gap-2 p-4">
            {!!run.progress?.message && (
              <Span className="text-[13px] text-ink-200">
                {run.progress.message}
              </Span>
            )}
            {run.progress?.setupFailures?.map((message) => (
              <Span key={message} className="text-xs text-accent-red">
                {message}
              </Span>
            ))}
            {!!run.log && (
              <>
                <Button onClick={() => setShowLog(!showLog)} className={action}>
                  {showLog ? "Hide installer log" : "Show installer log"}
                </Button>
                {showLog && (
                  <Text
                    selectable
                    className="rounded-md bg-inset p-3 font-mono text-xs text-ink-200"
                  >
                    {run.log}
                  </Text>
                )}
              </>
            )}
          </Div>
        </SettingsPanel>
      )}
    </Div>
  );
}
