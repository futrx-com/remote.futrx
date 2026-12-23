import { useRef } from "react";
import { ScrollView } from "react-native";
import type { AppInstallRun } from "@/modules/applications/models/application.ts";
import { Div, Span } from "@/core/ui/mobile/Dom";
import { Ico } from "@/core/ui/mobile/Ico";

export function ApplicationInstallRunCard({ run }: { run: AppInstallRun }) {
  const log = useRef<ScrollView>(null);

  return (
    <Div className="overflow-hidden rounded-card border border-line bg-surface">
      <Div className="border-b border-line px-3 py-2.5">
        <Div
          accessibilityRole="summary"
          className="flex items-center gap-2 text-[13px] font-semibold"
        >
          {run.state === "running" && (
            <>
              <Ico name="Loader" className="h-4 w-4 text-accent-blue" />
              <Span className="text-ink-50">Installing…</Span>
            </>
          )}
          {run.state === "succeeded" && (
            <>
              <Ico name="Check" className="h-4 w-4 text-accent-green" />
              <Span className="text-accent-green">Application installed</Span>
            </>
          )}
          {run.state === "failed" && (
            <>
              <Ico name="AlertCircle" className="h-4 w-4 text-accent-red" />
              <Span className="text-accent-red">Installation stopped</Span>
            </>
          )}
        </Div>
        <Span className="mt-1.5 text-[12px] text-ink-200">
          {run.progress.message}
        </Span>
        {run.progress.total != null && run.progress.total > 0 && (
          <Div className="mt-1">
            <Span className="text-[11.5px] text-ink-300">
              Projects: {run.progress.completed ?? 0}/{run.progress.total}
            </Span>
            {!!run.progress.currentItem && (
              <Span className="font-mono text-[11.5px] text-ink-300">
                Current project: {run.progress.currentItem}
              </Span>
            )}
          </Div>
        )}
        {run.state === "failed" && !!run.error && (
          <ScrollView className="mt-2 max-h-24" nestedScrollEnabled>
            <Span className="text-[11.5px] text-accent-red">{run.error}</Span>
          </ScrollView>
        )}
      </Div>
      {!!run.log && (
        <Div className="bg-inset">
          <Span className="px-3 pt-2 text-[10.5px] text-ink-400">
            Installer log
          </Span>
          <ScrollView
            ref={log}
            className="max-h-64"
            nestedScrollEnabled
            onContentSizeChange={() =>
              log.current?.scrollToEnd({ animated: false })
            }
          >
            <Span className="px-3 pb-3 pt-1.5 font-mono text-[11px] leading-snug text-ink-200">
              {run.log}
            </Span>
          </ScrollView>
        </Div>
      )}
    </Div>
  );
}
